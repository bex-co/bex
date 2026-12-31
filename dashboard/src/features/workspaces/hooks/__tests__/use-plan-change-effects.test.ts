import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderHook } from "@testing-library/react";

const mockUseQuery = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useQuery: (...args: unknown[]) => mockUseQuery(...args),
  useMutation: vi.fn(),
}));

import {
  codedGraphQLError,
  createSuccessQueryResult,
  uncodedGraphQLError,
} from "@/test/mocks/apollo";
import { usePlanChangeEffects } from "@/features/workspaces/hooks/use-plan-change-effects";

const refusal = (error: Error) => ({ data: undefined, loading: false, error });
const read = (plan: string | null = "scale") =>
  renderHook(() => usePlanChangeEffects("tea-1", plan)).result.current;

beforeEach(() => mockUseQuery.mockReset());

describe("usePlanChangeEffects", () => {
  it("answers bex-api's effects", () => {
    const effects = [
      { kind: "agent_idle_timeout", items: [], from: null, to: null },
    ];
    mockUseQuery.mockReturnValue(
      createSuccessQueryResult({ workspacePlanChangeEffects: effects }),
    );

    expect(read()).toEqual({
      effects,
      loading: false,
      failed: false,
      blockers: [],
    });
  });

  it("answers the Owner rule of an organization's plan as its one blocker", () => {
    mockUseQuery.mockReturnValue(
      refusal(codedGraphQLError("ORGANIZATION_PLAN_OWNER_REQUIRED")),
    );

    expect(read()).toEqual({
      effects: [],
      loading: false,
      failed: true,
      blockers: [{ kind: "organization_owner", items: [], limit: null }],
    });
  });

  it.each([
    ["any other refusal", codedGraphQLError("FORBIDDEN")],
    ["a failure with no code", uncodedGraphQLError("internal error")],
  ])("names no blocker for %s", (_name, error) => {
    mockUseQuery.mockReturnValue(refusal(error));

    expect(read()).toMatchObject({ effects: [], failed: true, blockers: [] });
  });

  it("asks nothing, and reports nothing, for a change that is no downgrade", () => {
    mockUseQuery.mockReturnValue(
      refusal(codedGraphQLError("ORGANIZATION_PLAN_OWNER_REQUIRED")),
    );

    expect(read(null)).toEqual({
      effects: [],
      loading: false,
      failed: false,
      blockers: [],
    });
    expect(mockUseQuery.mock.lastCall?.[1]).toMatchObject({ skip: true });
  });
});
