import { describe, expect, it, vi } from "vitest";
import { FirstServiceCreationCompletedDocument } from "@/graphql/definitions";
import { Route as ServiceCreate } from "../_serviceCreate";
import { Route as DatabaseCreate } from "../new.database";
import { Route as KeyValueCreate } from "../new.redis";
import { Route as EnvironmentService } from "../project.$projectId_.environment.$environmentId.$serviceTypeSlug.new";
import { Route as EnvironmentDatabase } from "../project.$projectId_.environment.$environmentId.new.database";
import { Route as EnvironmentKeyValue } from "../project.$projectId_.environment.$environmentId.new.redis";
import { Route as BlueprintCreate } from "../blueprint.new";

// w1/m686: a create page's loader reads whether this is the workspace's first
// resource, so the form opens, and a direct load is rendered, with its Project
// row in or out from the start. Only the forms that answer can change read it.
describe("the create routes' first resource read", () => {
  it.each<[string, { options: { loader?: unknown } }, boolean]>([
    ["/web/new and its siblings", ServiceCreate, true],
    ["/new/database", DatabaseCreate, true],
    ["/new/redis", KeyValueCreate, true],
    ["…/environment/$id/$type/new", EnvironmentService, false],
    ["…/environment/$id/new/database", EnvironmentDatabase, false],
    ["…/environment/$id/new/redis", EnvironmentKeyValue, false],
    ["/blueprint/new", BlueprintCreate, false],
  ])("%s", async (_path, route, reads) => {
    const query = vi.fn().mockResolvedValue({});
    const loader = route.options.loader as (args: object) => Promise<unknown>;
    // An environment route redirects when it finds no environment, as here.
    await loader({
      context: { client: { query }, workspaceId: "tea-1" },
      cause: "enter",
      params: { projectId: "prj-1", environmentId: "evm-1" },
    }).catch(() => undefined);
    const documents = query.mock.calls.map(([options]) => options.query);
    expect(documents.length).toBeGreaterThan(0);
    expect(documents.includes(FirstServiceCreationCompletedDocument)).toBe(
      reads,
    );
  });
});
