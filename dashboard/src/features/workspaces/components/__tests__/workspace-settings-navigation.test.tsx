import { render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { WORKSPACE_SETTINGS_SECTIONS } from "@/features/workspaces/lib/settings-sections";
import { WorkspaceSettingsNavigation } from "../workspace-settings-navigation";

describe("WorkspaceSettingsNavigation", () => {
  it("renders an accessible quick nav linking every settings section", () => {
    render(
      <WorkspaceSettingsNavigation
        className="sticky"
        sections={WORKSPACE_SETTINGS_SECTIONS}
      />,
    );

    const navigation = screen.getByRole("navigation", {
      name: "Settings sections",
    });
    expect(navigation).toHaveClass("sticky");

    const expected: [string, string][] = [
      ["General", "#general"],
      // w22/m402: every member sees the two-factor card, so every rail has it.
      ["Two-factor authentication", "#two-factor"],
      // w7/m465: and the Google login card beside it.
      ["Google login", "#google-login"],
      ["Team", "#team"],
      ["Notifications", "#notifications"],
      ["Agents", "#agents"],
      // w10/074: every caller's, as Render's Delete Workspace is.
      ["Danger Zone", "#danger-zone"],
    ];
    for (const [name, href] of expected) {
      expect(within(navigation).getByRole("link", { name })).toHaveAttribute(
        "href",
        href,
      );
    }
    expect(
      within(navigation).queryByRole("link", { name: "Inbound IP Rules" }),
    ).not.toBeInTheDocument();
  });
});
