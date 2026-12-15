import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import { ComposerSpendBanner } from "@/features/agent-sessions/components/composer-spend-banner";
import type { ComposerSpendGate } from "@/features/agent-environment/lib/spend";

const position = {
  platform: true,
  chargePoint: false,
  monthToDateUsd: 20,
  capUsd: 20,
  ownCapUsd: 20,
  limit: "cap" as const,
  heldUsd: 20,
  limitUsd: 20,
  beyondCredits: false,
  fraction: 1,
  level: "reached" as const,
};

// w2/m1124: a workspace whose cap already sits at its maximum is told to
// contact support for a higher limit, as a link.
describe("ComposerSpendBanner at the cap's maximum", () => {
  it("links support for a higher limit", () => {
    const gate = {
      kind: "reached",
      position,
      cause: "cap",
      canRaiseCap: false,
    } as ComposerSpendGate;
    render(<ComposerSpendBanner gate={gate} />);
    const banner = screen.getByTestId("composer-spend-banner");
    expect(banner).toHaveTextContent(
      "used $20.00 of its $20.00 monthly cap, the most it can be set to, so new sessions can't start. The cap resets on the 1st (UTC); contact support if you need a higher limit.",
    );
    expect(
      screen.getByRole("link", { name: "contact support" }),
    ).toHaveAttribute("href", "mailto:support@bex.co");
  });
});
