import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { ConnectionInfoPanel } from "@/features/databases/components/connection-info-panel";
import { DatabaseCredentialsCard } from "@/features/databases/components/database-credentials-card";
import { DatabaseNetworkingCard } from "@/features/databases/components/database-networking-card";
import { useAdminOnlyGates } from "@/features/capabilities/hooks/use-admin-only-actions";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";
import { codedGraphQLError } from "@/test/mocks/apollo";
import {
  ADMIN_ONLY_REASON,
  ROLE_REASON,
  adminOnlyAs,
} from "@/test/mocks/admin-only";

const reveal = vi.fn();
const saveAllowList = vi.fn();
const createCredential = vi.fn();
const deleteCredential = vi.fn();
const conn = vi.hoisted(() => ({ error: undefined as Error | undefined }));

vi.mock("@/features/databases/hooks/use-connection-info", () => ({
  useConnectionInfo: () => ({
    info: null,
    loading: false,
    error: conn.error,
    reveal,
    hide: vi.fn(),
  }),
}));
vi.mock("@/features/databases/hooks/use-access-control", () => ({
  useDatabaseAllowList: () => ({
    allowList: [{ cidrBlock: "203.0.113.0/24", description: "office" }],
    isPublic: true,
    environmentId: null,
    allowListPending: false,
    retryAllowList: vi.fn(),
    savingAllowList: false,
    saveAllowList,
  }),
  useDatabaseCredentials: () => ({
    credentials: [
      {
        username: "orders_user",
        default: false,
        createdAt: null,
        openConnections: null,
      },
      {
        username: "app",
        default: true,
        createdAt: null,
        openConnections: null,
      },
    ],
    credentialsPending: false,
    credentialsUnread: false,
    creatingCredential: false,
    deletingCredential: false,
    createCredential,
    deleteCredential,
  }),
}));

const DATABASE = {
  id: "dpg-orders",
  name: "orders",
  status: "available",
  suspended: "not_suspended",
};

beforeEach(() => {
  reveal.mockReset();
  saveAllowList.mockReset();
  createCredential.mockReset().mockResolvedValue(null);
  deleteCredential.mockReset().mockResolvedValue(true);
  conn.error = undefined;
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  adminOnlyAs("admin");
});

// Info's Networking and Credential Rotation cards (w6/m1096).
function renderAccessCards() {
  return render(
    <>
      <DatabaseCredentialsCard database={DATABASE} onChanged={vi.fn()} />
      <DatabaseNetworkingCard databaseId={DATABASE.id} />
    </>,
  );
}

async function tooltipOf(
  user: ReturnType<typeof userEvent.setup>,
  control: HTMLElement,
) {
  await user.hover(control.parentElement!);
  return (await screen.findByRole("tooltip")).textContent;
}

// w4/m594: in a protected environment only an Admin reveals a Postgres's
// connection info, pooled strings included (w6/m1096), or changes its IP
// rules (render.com/docs/projects). A Developer used to be offered both and
// read a 403 after the click.
describe("a protected Postgres's admin-only controls", () => {
  it("disables the connection-info reveal for a Developer with Render's reason, and sends nothing", async () => {
    adminOnlyAs("developer");
    const user = userEvent.setup();
    render(<ConnectionInfoPanel id="dpg-orders" isPublic poolerEnabled />);
    expect(useAdminOnlyGates).toHaveBeenCalledWith("database", "dpg-orders");
    const button = screen.getByRole("button", {
      name: /reveal connection info/i,
    });
    expect(button).toBeDisabled();
    expect(await tooltipOf(user, button)).toBe(ADMIN_ONLY_REASON);
    await user.click(button);
    expect(reveal).not.toHaveBeenCalled();
  });

  it("keeps the reveal for an Admin", async () => {
    const user = userEvent.setup();
    render(
      <ConnectionInfoPanel id="dpg-orders" isPublic poolerEnabled={false} />,
    );
    await user.click(
      screen.getByRole("button", { name: /reveal connection info/i }),
    );
    expect(reveal).toHaveBeenCalledTimes(1);
  });

  it("gives a Viewer the role reason", async () => {
    adminOnlyAs("viewer");
    const user = userEvent.setup();
    render(
      <ConnectionInfoPanel id="dpg-orders" isPublic poolerEnabled={false} />,
    );
    const button = screen.getByRole("button", {
      name: /reveal connection info/i,
    });
    expect(button).toBeDisabled();
    expect(await tooltipOf(user, button)).toBe(ROLE_REASON);
  });

  it("reads a raced refusal as the same reason", () => {
    conn.error = codedGraphQLError("PROTECTED_ENVIRONMENT_ADMIN_REQUIRED");
    render(
      <ConnectionInfoPanel id="dpg-orders" isPublic poolerEnabled={false} />,
    );
    expect(screen.getByRole("alert")).toHaveTextContent(ADMIN_ONLY_REASON);
  });

  // w6/448: Render's no-permission cards, as in database-credentials-card and
  // database-networking-card's own tests.
  it("draws the IP rules and credentials as locked cards for a Developer", () => {
    adminOnlyAs("developer");
    renderAccessCards();
    expect(
      screen.getAllByRole("heading").map((heading) => heading.textContent),
    ).toEqual(["Credentials", "Networking"]);
    expect(
      screen.getAllByRole("img", { name: ADMIN_ONLY_REASON }),
    ).toHaveLength(2);
    expect(screen.queryByRole("button")).toBeNull();
    expect(screen.queryByRole("textbox")).toBeNull();
  });

  it("keeps the IP rules and credentials management for an Admin", async () => {
    const user = userEvent.setup();
    renderAccessCards();
    await user.type(
      screen.getByRole("textbox", { name: "New CIDR block" }),
      "198.51.100.0/24",
    );
    await user.click(screen.getByRole("button", { name: "Add" }));
    await user.click(screen.getByRole("button", { name: "Save allowlist" }));
    expect(saveAllowList).toHaveBeenCalledTimes(1);
    const addCred = screen.getByRole("button", {
      name: "New default credential",
    });
    expect(addCred).toBeEnabled();
    const credentials = screen.getByRole("table");
    expect(
      within(credentials).getByRole("button", { name: "Delete orders_user" }),
    ).toBeEnabled();
    await user.click(addCred);
    await user.type(
      screen.getByRole("textbox", { name: "Username" }),
      "admin_rot",
    );
    await user.click(screen.getByRole("button", { name: "Create Credential" }));
    expect(createCredential).toHaveBeenCalledWith("admin_rot");
  });
});
