import { useLayoutEffect } from "react";
import { act, renderHook } from "@testing-library/react";
import { expect, it } from "vitest";
import { useNameField } from "@/features/services/hooks/use-name-field";

const on = (gitUrl: string, proposal: string) => ({
  source: { tab: "git" as const, selectedRepo: null, gitUrl },
  proposal,
});

// The mark on an empty name would flash between the two.
it("goes from an erased name to another source's with no empty field between", () => {
  const shown: string[] = [];
  const { result, rerender } = renderHook(
    ({ source, proposal }) => {
      const field = useNameField(source, proposal);
      useLayoutEffect(() => void shown.push(field.name));
      return field;
    },
    { initialProps: on("https://example.com/a/web", "web") },
  );
  act(() => result.current.edit(""));
  // A later proposal for the same source, as the free form of a taken name.
  rerender(on("https://example.com/a/web", "web-2"));
  expect(result.current.name).toBe("");

  rerender(on("https://example.com/a/api", "api"));
  rerender(on("https://example.com/b/api", "api"));
  expect(shown).toEqual(["web", "", "", "api", "api"]);
});
