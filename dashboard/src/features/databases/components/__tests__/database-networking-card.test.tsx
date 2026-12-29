import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { DatabaseNetworkingCard } from "@/features/databases/components/database-networking-card";
import { useAdminOnlyGates } from "@/features/capabilities/hooks/use-admin-only-actions";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import {
  ADMIN_ONLY_REASON,
  CHECKING,
  adminOnlyAs,
} from "@/test/mocks/admin-only";
import { CREATE_REASON, mockCapabilities } from "@/test/mocks/capabilities";

const useDatabaseAllowListArgs = vi.fn();
const useDatabaseCredentials = vi.fn();
const saveAllowList = vi.fn();
const retryAllowList = vi.fn();
let allowList: { cidrBlock: string; description: string }[] | null = [];
let allowListPending = false;
let isPublic: boolean | undefined = true;

vi.mock("@/features/databases/hooks/use-access-control", () => ({
  useDatabaseAllowList: (...args: unknown[]) => {
    useDatabaseAllowListArgs(...args);
    return {
      allowList,
      isPublic,
      environmentId: null,
      allowListPending,
      retryAllowList,
      savingAllowList: false,
      saveAllowList,
    };
  },
  useDatabaseCredentials: (...args: unknown[]) =>
    useDatabaseCredentials(...args),
}));

beforeEach(() => {
  adminOnlyAs("admin");
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  useDatabaseAllowListArgs.mockReset();
  saveAllowList.mockReset().mockResolvedValue(true);
  retryAllowList.mockReset();
  allowList = [];
  allowListPending = false;
  isPublic = true;
});

function renderCard() {
  return render(<DatabaseNetworkingCard databaseId="dpg-source" />);
}

// w6/m1096: Render's Info page has a Networking card of its own, titled
// Networking with no description, holding the inbound IP rules; the
// credentials are the Credential Rotation card's.
describe("DatabaseNetworkingCard", () => {
  it("is Render's Networking card, reading this database's list and no credentials", () => {
    const { container } = renderCard();

    expect(
      screen.getByRole("heading", { level: 2, name: "Networking" }),
    ).toBeInTheDocument();
    expect(
      container.querySelector('[data-slot="card-description"]'),
    ).toBeNull();
    expect(useDatabaseAllowListArgs).toHaveBeenLastCalledWith("dpg-source");
    expect(useDatabaseCredentials).not.toHaveBeenCalled();
    expect(
      screen.queryByRole("button", { name: "New default credential" }),
    ).toBeNull();
    expect(screen.queryByText("Credential Rotation")).toBeNull();
  });

  it("names the allowlist inputs", () => {
    renderCard();
    expect(
      screen.getByRole("textbox", { name: "New CIDR block" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("textbox", { name: "New rule description" }),
    ).toBeInTheDocument();
  });

  it("saves the edited list through the hook", async () => {
    allowList = [{ cidrBlock: "203.0.113.0/24", description: "office" }];
    const user = userEvent.setup();
    renderCard();

    await user.type(
      screen.getByRole("textbox", { name: "New CIDR block" }),
      "198.51.100.0/24",
    );
    await user.click(screen.getByRole("button", { name: "Add" }));
    await user.click(screen.getByRole("button", { name: "Save allowlist" }));
    expect(saveAllowList).toHaveBeenCalledExactlyOnceWith([
      { cidrBlock: "203.0.113.0/24", description: "office" },
      { cidrBlock: "198.51.100.0/24", description: "" },
    ]);
  });

  it("says external connections are disabled on a database that is not public", () => {
    isPublic = false;
    renderCard();
    expect(
      screen.getByText(
        "External connections are disabled. Save one or more IP rules to enable access.",
      ),
    ).toBeInTheDocument();
  });

  // w35/m1144: a save replaces the whole list, so an unread one offers no
  // edit, only a retry, under the card's own title.
  it("offers a retry, not an editor, when the list cannot be read", async () => {
    allowList = null;
    const user = userEvent.setup();
    renderCard();

    expect(
      screen.getByRole("heading", { level: 2, name: "Networking" }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("textbox", { name: "New CIDR block" }),
    ).toBeNull();
    await user.click(screen.getByRole("button", { name: /retry|try again/i }));
    expect(retryAllowList).toHaveBeenCalledOnce();
  });
});

// w6/448: Render's Networking card for a member without
// `updateDatabaseIPAllowList` holds only its title and the reason.
describe("DatabaseNetworkingCard permission", () => {
  it.each([
    ["a Viewer", CREATE_REASON],
    ["a Developer in a protected environment", ADMIN_ONLY_REASON],
  ])("is a title and a lock for %s, reading no rules", async (who, reason) => {
    allowList = [{ cidrBlock: "203.0.113.0/24", description: "office" }];
    if (who === "a Viewer") {
      vi.mocked(useCapabilities).mockReturnValue(
        mockCapabilities({ role: "VIEWER", canCreate: false }),
      );
    } else {
      adminOnlyAs("developer");
    }
    const user = userEvent.setup();
    renderCard();

    expect(screen.getAllByRole("heading")).toHaveLength(1);
    expect(
      screen.getByRole("heading", { level: 2, name: "Networking" }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("textbox")).toBeNull();
    expect(screen.queryByRole("button")).toBeNull();
    expect(useDatabaseAllowListArgs).not.toHaveBeenCalled();
    const lock = screen.getByRole("img", { name: reason });
    await user.hover(lock.parentElement!);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(reason);
  });

  // The fields stay on: one turned off for a check loses the cursor
  // (w3-routine/285).
  it("lists the rules and holds the buttons while the permission is checked", () => {
    const gate = vi.fn(() => CHECKING);
    vi.mocked(useAdminOnlyGates).mockReturnValue(gate);
    allowList = [{ cidrBlock: "203.0.113.0/24", description: "office" }];
    renderCard();

    expect(useAdminOnlyGates).toHaveBeenLastCalledWith(
      "database",
      "dpg-source",
      undefined,
    );
    expect(gate).toHaveBeenLastCalledWith("update_ip_allow_list");
    expect(screen.getByDisplayValue("203.0.113.0/24")).toBeEnabled();
    expect(
      screen.getByRole("button", { name: "Save allowlist" }),
    ).toBeDisabled();
    expect(screen.queryByRole("img")).toBeNull();
  });
});

// w4/m315: the allowlist read lands after the page's database read. Until it
// does, the list is unknown: the card must not say a public database has no
// rules (Render reads an empty list as external access blocked).
describe("DatabaseNetworkingCard pending list", () => {
  it("previews rule rows instead of the empty text while the list loads", () => {
    allowList = null;
    allowListPending = true;
    const { container } = renderCard();

    expect(screen.queryByText(/No IP rules/)).toBeNull();
    const rows = container.querySelector('[data-preview="ip-rule-rows"]');
    expect(rows?.children).toHaveLength(2);
    expect(
      screen.getByRole("textbox", { name: "New CIDR block" }),
    ).toBeDisabled();
    expect(
      screen.getByRole("button", { name: "Save allowlist" }),
    ).toBeDisabled();
  });

  it("lists the effective rules once they arrive", () => {
    allowList = [
      { cidrBlock: "0.0.0.0/0", description: "" },
      { cidrBlock: "::/0", description: "" },
    ];
    const { container } = renderCard();

    expect(
      screen.getByRole("textbox", { name: "CIDR block for rule 1" }),
    ).toHaveValue("0.0.0.0/0");
    expect(
      screen.getByRole("textbox", { name: "CIDR block for rule 2" }),
    ).toHaveValue("::/0");
    expect(container.querySelector('[data-preview="ip-rule-rows"]')).toBeNull();
    expect(
      screen.getByRole("textbox", { name: "New CIDR block" }),
    ).toBeEnabled();
  });

  it("says a loaded empty list has no rules", () => {
    renderCard();

    expect(screen.getByText(/No IP rules/)).toBeInTheDocument();
  });
});
