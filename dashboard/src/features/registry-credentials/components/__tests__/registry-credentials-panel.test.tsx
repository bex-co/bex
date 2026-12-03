import { describe, it, expect, vi, beforeEach } from "vitest";
import { act, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { codedGraphQLError } from "@/test/mocks/apollo";
import { stubGravatar } from "@/test/gravatar";
import { RegistryCredentialsPanel } from "@/features/registry-credentials/components/registry-credentials-panel";
import type { RegistryCredentialView } from "@/features/registry-credentials/types";

const state: {
  credentials: RegistryCredentialView[];
  loading: boolean;
  error: Error | undefined;
} = { credentials: [], loading: false, error: undefined };
const refetch = vi.fn();
vi.mock(
  "@/features/registry-credentials/hooks/use-registry-credentials",
  () => ({
    useRegistryCredentials: () => ({ ...state, refetch }),
  }),
);

const remove = vi.fn();
vi.mock(
  "@/features/registry-credentials/hooks/use-delete-registry-credential",
  () => ({
    useDeleteRegistryCredential: () => ({ remove, deleting: null }),
  }),
);

vi.mock(
  "@/features/registry-credentials/components/create-registry-credential-dialog",
  () => ({
    CreateRegistryCredentialDialog: () => null,
  }),
);

// The roster's uploads by email, as the Created by cell looks them up.
const uploads: Record<string, string> = {};
vi.mock("@/features/avatars/hooks/use-member-avatar", () => ({
  useMemberAvatarURL: (email: string | null) =>
    (email && uploads[email]) || null,
}));
vi.mock("@/config/config", () => ({
  config: { apiBaseUrl: "https://api.bex.test" },
}));

function cred(
  overrides: Partial<RegistryCredentialView> = {},
): RegistryCredentialView {
  return {
    id: "rgc-1",
    name: "GHCR prod",
    registry: "GITHUB",
    host: "ghcr.io",
    username: "alice",
    expiresAt: null,
    status: "active",
    createdByEmail: null,
    createdAt: null,
    ...overrides,
  };
}

beforeEach(() => {
  state.credentials = [];
  state.loading = false;
  state.error = undefined;
  refetch.mockReset();
  remove.mockReset();
  for (const email of Object.keys(uploads)) delete uploads[email];
});

const gravatar = stubGravatar();

describe("RegistryCredentialsPanel", () => {
  it("lists the workspace's credentials", () => {
    state.credentials = [
      cred({ id: "rgc-1", name: "GHCR prod" }),
      cred({
        id: "rgc-2",
        name: "docker.io",
        registry: "DOCKER",
        host: "docker.io",
      }),
    ];
    render(<RegistryCredentialsPanel />);

    expect(screen.getByText("GHCR prod")).toBeInTheDocument();
    expect(screen.getByText("docker.io")).toBeInTheDocument();
  });

  it("shows an empty state with no credentials", () => {
    render(<RegistryCredentialsPanel />);
    expect(screen.getByText("No registry credentials")).toBeInTheDocument();
  });

  // w3/m305: production's Workspace Settings grew 132 px (152 at 390) when the
  // list settled from two bars into the empty state; the frame is now that
  // state's own box, its copy reserved invisibly so it wraps the same way.
  it("keeps the empty state's frame while its first read loads", () => {
    const empty = render(<RegistryCredentialsPanel />);
    const settled = empty.getByText("No registry credentials").parentElement!;
    const settledShape = {
      className: settled.className,
      children: [...settled.children].map((child) => child.tagName),
    };
    empty.unmount();

    state.loading = true;
    render(<RegistryCredentialsPanel />);
    const frame = screen.getByTestId("registry-credentials-loading-frame");
    expect({
      className: frame.className,
      children: [...frame.children].map((child) => child.tagName),
    }).toEqual({ ...settledShape, children: ["DIV", "P", "P"] });
    expect(settledShape.children).toEqual(["DIV", "P", "P"]);
    expect(frame).toHaveTextContent("No registry credentials");
    expect(screen.queryByRole("table")).not.toBeInTheDocument();
  });

  it("shows a forbidden state and not the table when the query 403s", () => {
    state.error = codedGraphQLError("FORBIDDEN");
    render(<RegistryCredentialsPanel />);
    expect(screen.getByText("Not authorized")).toBeInTheDocument();
    expect(screen.queryByRole("table")).not.toBeInTheDocument();
  });

  it("shows a generic error state for any other failure", () => {
    state.error = new Error("boom");
    render(<RegistryCredentialsPanel />);
    expect(
      screen.getByText("Couldn't load registry credentials"),
    ).toBeInTheDocument();
  });

  it("shows an Expired badge for an expired credential and Never expires for one with none", () => {
    state.credentials = [
      cred({
        id: "rgc-1",
        status: "expired",
        expiresAt: "2020-01-01T00:00:00Z",
      }),
      cred({ id: "rgc-2", status: "active", expiresAt: null }),
      // Zone-less input parses as local time, so the long-form date holds in
      // any runner TZ.
      cred({
        id: "rgc-3",
        name: "Quay staging",
        status: "active",
        expiresAt: "2027-07-16T12:00:00",
      }),
    ];
    render(<RegistryCredentialsPanel />);
    expect(screen.getByText("Expired")).toBeInTheDocument();
    expect(screen.getByText("Never expires")).toBeInTheDocument();
    expect(screen.getByText("Expires July 16, 2027")).toBeInTheDocument();
  });

  it("a failed delete does not refetch — the credential stays listed", async () => {
    state.credentials = [cred()];
    remove.mockResolvedValue(false);
    const user = userEvent.setup();
    render(<RegistryCredentialsPanel />);

    await user.click(
      screen.getByRole("button", {
        name: "Delete registry credential GHCR prod",
      }),
    );
    const dialog = await screen.findByRole("alertdialog");
    await user.click(
      within(dialog).getAllByRole("button", { name: "Delete" })[0],
    );

    expect(remove).toHaveBeenCalledWith("rgc-1", "GHCR prod");
    expect(refetch).not.toHaveBeenCalled();
    expect(screen.getByText("GHCR prod")).toBeInTheDocument();
  });

  it("a successful delete refetches the list", async () => {
    state.credentials = [cred()];
    remove.mockResolvedValue(true);
    const user = userEvent.setup();
    render(<RegistryCredentialsPanel />);

    await user.click(
      screen.getByRole("button", {
        name: "Delete registry credential GHCR prod",
      }),
    );
    const dialog = await screen.findByRole("alertdialog");
    await user.click(
      within(dialog).getAllByRole("button", { name: "Delete" })[0],
    );

    expect(refetch).toHaveBeenCalled();
  });
});

// w1/m756: Render's "Created by" column, before Created: the creator's avatar
// at 20 px and their email, cut short in a 180 px column; the image is the
// member's upload, else their Gravatar, else their monogram; no person known
// reads "—".
describe("RegistryCredentialsPanel — Created by (w1/m756)", () => {
  function createdByCell() {
    const header = screen.getByRole("columnheader", { name: "Created by" });
    const headers = within(header.closest("tr")!).getAllByRole("columnheader");
    const column = headers.indexOf(header);
    const row = screen.getAllByRole("row")[1];
    return { header, headers, cell: within(row).getAllByRole("cell")[column] };
  }

  it("sits before Created, at Render's width", () => {
    state.credentials = [cred({ createdByEmail: "ada@example.com" })];
    render(<RegistryCredentialsPanel />);
    const { header, headers } = createdByCell();
    expect(headers.map((h) => h.textContent)).toEqual([
      "Name",
      "Username",
      "Expiry",
      "Created by",
      "Created",
      expect.any(String),
    ]);
    expect(header).toHaveClass("w-[180px]", "max-w-[180px]");
  });

  it("shows the creator's upload and email", () => {
    uploads["ada@example.com"] = "/v1/avatars/a1";
    state.credentials = [cred({ createdByEmail: "ada@example.com" })];
    render(<RegistryCredentialsPanel />);
    const { cell } = createdByCell();
    expect(cell).toHaveTextContent("ada@example.com");
    expect(
      within(cell).getByRole("img", {
        name: "User-uploaded Avatar for ada@example.com",
      }),
    ).toHaveClass("size-5");
    expect(within(cell).getByTitle("ada@example.com")).toHaveClass("truncate");
    expect(gravatar.probes).toEqual([]);
  });

  it("shows a former member's Gravatar: no upload from the roster", async () => {
    gravatar.answer(true);
    state.credentials = [cred({ createdByEmail: "bob@example.com" })];
    render(<RegistryCredentialsPanel />);
    const { cell } = createdByCell();
    expect(
      await within(cell).findByRole("img", {
        name: "Gravatar for bob@example.com",
      }),
    ).toBeInTheDocument();
  });

  it("shows the monogram when the creator has neither", async () => {
    state.credentials = [cred({ createdByEmail: "bob@example.com" })];
    render(<RegistryCredentialsPanel />);
    const { cell } = createdByCell();
    await act(async () => {});
    expect(cell.querySelector('[data-slot="monogram"]')).toHaveTextContent("B");
  });

  it("reads an em dash, with no avatar and no Gravatar request, when no person is known", async () => {
    state.credentials = [cred({ createdByEmail: null })];
    render(<RegistryCredentialsPanel />);
    const { cell } = createdByCell();
    await act(async () => {});
    expect(cell).toHaveTextContent("—");
    expect(cell.querySelector("img, [data-slot='monogram']")).toBeNull();
    expect(gravatar.probes).toEqual([]);
  });
});
