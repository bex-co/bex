import { describe, expect, it } from "vitest";
import type { EnvironmentView } from "@/features/environments/hooks/use-environments";
import type { ProjectView } from "@/features/projects/hooks/use-projects";
import type { ResourceRow } from "@/features/projects/types";
import {
  groupMoveCandidates,
  matchesMoveSearch,
  moveCandidates,
} from "../move-candidates";

const row = (
  id: string,
  kind: ResourceRow["kind"] = "service",
  over: Partial<ResourceRow> = {},
) => ({ id, name: id, kind, ...over }) as ResourceRow;

const sandboxGroup = (id: string, environmentId: string | null) =>
  row(id, "sandboxgroup", {
    sandboxGroup: { environmentId } as ResourceRow["sandboxGroup"],
  });

const environment = (
  id: string,
  projectId: string,
  over: Partial<EnvironmentView> = {},
) =>
  ({
    id,
    projectId,
    name: id,
    serviceIds: [],
    databaseIds: [],
    keyValueIds: [],
    envGroupIds: [],
    ...over,
  }) as unknown as EnvironmentView;

const project = (id: string, over: Partial<ProjectView> = {}) =>
  ({
    id,
    name: id,
    serviceIds: [],
    databaseIds: [],
    keyValueIds: [],
    ...over,
  }) as unknown as ProjectView;

describe("moveCandidates", () => {
  const placement = {
    projects: [
      project("shop", { serviceIds: ["web", "loose"] }),
      project("tools", { databaseIds: ["dpg"] }),
    ],
    environments: [
      environment("evm-davm6imde41s73canq0g", "shop", { serviceIds: ["web"] }),
      environment("evm-ops", "tools", { databaseIds: ["dpg"] }),
    ],
  };
  const where = (targetId: string, rows: ResourceRow[]) =>
    moveCandidates(targetId, rows, placement).map((c) => [
      c.row.id,
      c.project?.id,
      c.environment?.id,
    ]);

  it("says where each resource is, and leaves out the environment's own", () => {
    expect(
      where("evm-ops", [
        row("web"),
        row("loose"),
        row("alone", "keyvalue"),
        row("dpg", "database"),
        sandboxGroup("sbg-out", null),
        sandboxGroup("sbg-in", "evm-ops"),
      ]),
    ).toEqual([
      ["web", "shop", "evm-davm6imde41s73canq0g"],
      // In its project but in none of its environments, which no write
      // leaves since w1/m764: offered as ungrouped, where a move places it.
      ["loose", undefined, undefined],
      ["alone", undefined, undefined],
      ["sbg-out", undefined, undefined],
    ]);
  });

  it("knows the environment by either spelling of its id", () => {
    const rows = [
      row("web"),
      sandboxGroup("sbg-old", "env-davm6imde41s73canq0g"),
    ];
    expect(where("env-davm6imde41s73canq0g", rows)).toEqual([]);
    expect(where("evm-ops", rows).map(([id]) => id)).toEqual([
      "web",
      "sbg-old",
    ]);
  });
});

describe("groupMoveCandidates", () => {
  it("lists the ungrouped first, then each project by name, by environment and name", () => {
    const projects = [project("shop 10"), project("shop 9"), project("Api")];
    const environments = [
      environment("staging", "shop 10", { serviceIds: ["b", "web 10"] }),
      environment("Production", "shop 10", { serviceIds: ["z", "web 9"] }),
      environment("ops", "Api", { serviceIds: ["api"] }),
      environment("dev", "shop 9", { serviceIds: ["nine"] }),
    ];
    projects[0].serviceIds = ["loose"];
    const rows = [
      ..."b,z,web 10,web 9,nine,api,loose".split(",").map((id) => row(id)),
      sandboxGroup("sbg", null),
      row("alone", "database"),
    ];
    const groups = groupMoveCandidates(
      moveCandidates("elsewhere", rows, { projects, environments }),
      "en",
    );
    expect(
      groups.map((group) => [
        group.project?.name,
        group.candidates.map((c) => c.row.name),
      ]),
    ).toEqual([
      // A resource in its project but none of its environments (none is
      // left since w1/m764) is among the ungrouped.
      [undefined, ["alone", "loose", "sbg"]],
      ["Api", ["api"]],
      ["shop 9", ["nine"]],
      // Production's, then staging's.
      ["shop 10", ["web 9", "z", "b", "web 10"]],
    ]);
  });

  it("keeps two projects that share a name apart", () => {
    const same = (id: string, service: string) =>
      project(id, { name: "shop", serviceIds: [service] });
    const groups = groupMoveCandidates(
      moveCandidates("elsewhere", [row("a"), row("b")], {
        projects: [same("prj-1", "a"), same("prj-2", "b")],
        environments: [
          environment("evm-1", "prj-1", { serviceIds: ["a"] }),
          environment("evm-2", "prj-2", { serviceIds: ["b"] }),
        ],
      }),
      "en",
    );
    expect(
      groups.map((g) => [g.project?.id, g.candidates.map((c) => c.row.id)]),
    ).toEqual([
      ["prj-1", ["a"]],
      ["prj-2", ["b"]],
    ]);
  });
});

describe("matchesMoveSearch", () => {
  it.each([
    ["", "web-public-api", true],
    ["PUBLIC", "web-public-api", true],
    ["ublic", "web-public-api", true],
    // Render drops the spaces and slashes typed.
    ["web api", "web-public-api", true],
    ["web/public", "web-public-api", true],
    ["wpa", "web-public-api", true],
    ["ga", "myGreatApp", true],
    // A letter from the middle of a word is not the start of one.
    ["wba", "web-public-api", false],
    ["api web", "web-public-api", false],
    ["ra", "myGreatApp", false],
    ["zzz", "web-public-api", false],
  ])("%j against %j is %j", (query, name, matches) => {
    expect(matchesMoveSearch({ id: "srv-1", name }, query)).toBe(matches);
  });

  it("finds an id only when it is whole", () => {
    const web = { id: "srv-abc123", name: "web" };
    expect(matchesMoveSearch(web, " SRV-abc123 ")).toBe(true);
    expect(matchesMoveSearch(web, "srv-abc")).toBe(false);
  });
});
