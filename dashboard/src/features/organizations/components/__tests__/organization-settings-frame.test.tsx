import { describe, expect, it } from "vitest";
import { hydrateAcrossBoundary, serverRendered } from "@/test/hydration";
import { TwoFactorSelect } from "@/features/organizations/components/organization-settings-frame";

// w1/m792 t008: on a direct load of org Settings, Radix drew the 2FA
// dropdown's value only once the page hydrated (its item portals the text
// in), so the server's frame showed an empty dropdown that filled in a
// moment later. The value is now the trigger's own children.
describe("TwoFactorSelect", () => {
  it("draws the saved choice in the server's markup, before hydration", () => {
    const enforced = serverRendered(
      <TwoFactorSelect choice="everyone" readOnly />,
    );
    expect(
      enforced.getByRole("combobox", {
        name: "Require two-factor authentication",
      }),
    ).toHaveTextContent("Enforce 2FA for all users");

    const none = serverRendered(<TwoFactorSelect choice="none" readOnly />);
    expect(none.getByRole("combobox")).toHaveTextContent("Do not enforce 2FA");
  });

  it("shows Render's placeholder with no choice", () => {
    const { getByRole } = serverRendered(
      <TwoFactorSelect choice={null} readOnly />,
    );
    expect(getByRole("combobox")).toHaveTextContent("Select an option");
  });

  it("hydrates the server's markup without a mismatch", () => {
    const now = Date.UTC(2026, 11, 6);
    const probe = hydrateAcrossBoundary(
      <TwoFactorSelect choice="everyone" readOnly />,
      { serverNow: now, clientNow: now },
    );
    expect(probe.recovered).toEqual([]);
  });
});
