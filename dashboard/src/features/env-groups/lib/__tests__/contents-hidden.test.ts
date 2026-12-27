import { describe, expect, it } from "vitest";
import {
  contentsHidden,
  envGroupCount,
} from "@/features/env-groups/lib/contents-hidden";
import { mapEnvGroup } from "@/features/env-groups/hooks/use-env-groups";

/** The EnvGroup bex-api answers, with its own null for an unset field. */
function answered(over: {
  revision?: string;
  availability?: string | null;
  envVars?: { __typename: "EnvGroupVar"; key: string }[];
}) {
  return mapEnvGroup({
    __typename: "EnvGroup",
    id: "evg-1",
    name: "shared",
    ownerId: "tea-1",
    environmentId: null,
    createdAt: "2026-12-26T00:00:00Z",
    updatedAt: "2026-12-26T00:00:00Z",
    revision: "egr1_A",
    availability: null,
    serviceLinks: [],
    envVars: [],
    secretFiles: [],
    ...over,
  })!;
}

describe("contentsHidden", () => {
  it("tells names left out of the answer from an empty group and from a save in progress", () => {
    const empty = answered({});
    const hidden = answered({ revision: "" });
    const saving = answered({ revision: "", availability: "busy" });

    expect([empty, hidden, saving].map(contentsHidden)).toEqual([
      false,
      true,
      false,
    ]);
    expect(envGroupCount(empty, "envVarKeys")).toBe(0);
    expect(envGroupCount(hidden, "envVarKeys")).toBeNull();
    expect(
      envGroupCount(
        answered({ envVars: [{ __typename: "EnvGroupVar", key: "A" }] }),
        "envVarKeys",
      ),
    ).toBe(1);
  });
});
