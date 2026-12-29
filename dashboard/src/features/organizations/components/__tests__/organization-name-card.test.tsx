import { useState } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { OrganizationNameCard } from "@/features/organizations/components/organization-name-card";

// Stands in for bex-api and the cache: a rename answers the org, which the
// cache merges into the page, so the card re-renders with the stored name.
const stored = vi.hoisted(() => ({ publish: (_name: string) => {} }));
const rename = vi.fn(async (name: string) => {
  stored.publish(name.toUpperCase());
  return true;
});
vi.mock("@/features/organizations/hooks/use-rename-organization", () => ({
  useRenameOrganization: () => ({ rename, saving: false }),
}));

function CachedCard({ initial }: { initial: string }) {
  const [name, setName] = useState(initial);
  stored.publish = setName;
  return <OrganizationNameCard organizationId="org-1" name={name} canRename />;
}

const name = () => screen.getByRole("textbox", { name: "Name" });
const edit = (user: ReturnType<typeof userEvent.setup>) =>
  user.click(screen.getByRole("button", { name: "Edit organization name" }));

beforeEach(() => {
  rename.mockClear();
});

// w22/162: Render's RowInput, read-only until Edit.
describe("OrganizationNameCard", () => {
  it("shows a name saved elsewhere and offers nothing to save", () => {
    const { rerender } = render(
      <OrganizationNameCard organizationId="org-1" name="Acme" canRename />,
    );
    rerender(
      <OrganizationNameCard organizationId="org-1" name="Globex" canRename />,
    );
    expect(name()).toHaveValue("Globex");
    expect(name()).toBeDisabled();
    expect(screen.queryByRole("button", { name: "Save changes" })).toBeNull();
  });

  it("closes on the stored name once saved", async () => {
    const user = userEvent.setup();
    render(<CachedCard initial="Acme" />);
    await edit(user);
    await user.clear(name());
    await user.type(name(), " Acme Labs ");
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    expect(rename).toHaveBeenCalledWith("Acme Labs");
    expect(name()).toHaveValue("ACME LABS");
    expect(name()).toBeDisabled();
  });

  it("keeps an edit open while the saved name changes under it", async () => {
    const user = userEvent.setup();
    const { rerender } = render(
      <OrganizationNameCard organizationId="org-1" name="Acme" canRename />,
    );
    await edit(user);
    await user.type(name(), " Labs");
    rerender(
      <OrganizationNameCard organizationId="org-1" name="Globex" canRename />,
    );
    expect(name()).toHaveValue("Acme Labs");
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(name()).toHaveValue("Globex");
  });

  it("refuses a blank or invalid name with the label rule", async () => {
    const user = userEvent.setup();
    render(
      <OrganizationNameCard organizationId="org-1" name="Acme" canRename />,
    );
    await edit(user);
    const save = screen.getByRole("button", { name: "Save changes" });
    await user.clear(name());
    expect(save).toBeDisabled();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Enter a name of up to 100 characters",
    );
    await user.type(name(), "a".repeat(101));
    expect(save).toBeDisabled();
    expect(rename).not.toHaveBeenCalled();
  });

  it("shows anyone but an Owner the name read-only with the reason", () => {
    render(
      <OrganizationNameCard
        organizationId="org-1"
        name="Acme"
        canRename={false}
      />,
    );
    expect(name()).toBeDisabled();
    expect(
      screen.queryByRole("button", { name: "Edit organization name" }),
    ).toBeNull();
    // The row's own description (w22/170).
    expect(name()).toHaveAccessibleDescription(
      "Only Owners can rename the organization.",
    );
  });

  it("gives an Owner no reason", () => {
    render(
      <OrganizationNameCard organizationId="org-1" name="Acme" canRename />,
    );
    expect(name()).not.toHaveAccessibleDescription();
    expect(
      screen.queryByText("Only Owners can rename the organization."),
    ).toBeNull();
  });
});
