import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApiKeyRow } from "@/features/api-keys/components/api-key-row";
import type { ApiKeyView } from "@/features/api-keys/types";
import { hydrateAcrossBoundary } from "@/test/hydration";

const copy = vi.fn();
vi.mock("@/common/hooks/use-copy-to-clipboard", () => ({
  useCopyToClipboard: () => ({ copied: false, copy }),
}));

const entry: ApiKeyView = {
  id: "key-1",
  name: "deploy-agent",
  workspaceId: "tea-other",
  workspaceName: "Workspace Other",
  createdAt: "2026-07-01T00:00:00Z",
  lastUsedAt: "2026-07-05T00:00:00Z",
  permissions: { all: true, grants: [] },
};

beforeEach(() => {
  vi.setSystemTime(new Date("2026-07-08T00:00:00Z"));
});

describe("ApiKeyRow — metadata columns (w4/m13/t003, w4/m105, w9/132)", () => {
  it("shows client_id with a copy affordance beside the ages, and the workspace the key acts in", () => {
    const { container } = render(
      <table>
        <tbody>
          <ApiKeyRow entry={entry} onRevoke={vi.fn()} revoking={false} />
        </tbody>
      </table>,
    );
    expect(screen.getByText("key-1")).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Copy client ID for deploy-agent" }),
    ).toBeInTheDocument();
    expect(screen.getByText("3d")).toBeInTheDocument(); // 2026-07-05 → 2026-07-08
    // Render's columns (name, permissions, key, created, last used, revoke)
    // and the key's workspace.
    expect(container.querySelectorAll("td")).toHaveLength(7);
    expect(screen.getByText("Workspace Other")).toBeInTheDocument();
  });

  it("renders a 'Never' last-used for a key that never was", () => {
    render(
      <table>
        <tbody>
          <ApiKeyRow
            entry={{ ...entry, lastUsedAt: null }}
            onRevoke={vi.fn()}
            revoking={false}
          />
        </tbody>
      </table>,
    );
    expect(screen.getByText("Never")).toBeInTheDocument();
  });

  // w6/m102: the relative ages in this row are rendered during the settings
  // route's blocking SSR pass, then again at hydration against a fresh
  // Date.now(). A bucket boundary crossed in between ("59m" → "1h" here) used to
  // surface as React error #418; RelativeAge carries the guard.
  it("hydrates across a relative-age bucket boundary without a React #418", () => {
    const lastUsedAt = "2026-07-08T00:00:00Z";
    const row = (
      <table>
        <tbody>
          <ApiKeyRow
            entry={{ ...entry, lastUsedAt }}
            onRevoke={vi.fn()}
            revoking={false}
          />
        </tbody>
      </table>
    );

    const { html, recovered } = hydrateAcrossBoundary(row, {
      serverNow: Date.parse(lastUsedAt) + 59 * 60_000,
      clientNow: Date.parse(lastUsedAt) + 60 * 60_000,
    });
    expect(html).toContain(">59m<");
    expect(recovered).toEqual([]);
  });
});

describe("ApiKeyRow — revoke with confirmation (w4/m8/t002)", () => {
  it("does not revoke on the row button alone — a confirmation dialog gates it", async () => {
    const onRevoke = vi.fn();
    const user = userEvent.setup();
    render(
      <table>
        <tbody>
          <ApiKeyRow entry={entry} onRevoke={onRevoke} revoking={false} />
        </tbody>
      </table>,
    );

    await user.click(
      screen.getByRole("button", { name: "Revoke API key deploy-agent" }),
    );
    expect(onRevoke).not.toHaveBeenCalled();
    expect(await screen.findByText("Revoke deploy-agent?")).toBeInTheDocument();
  });

  it("revokes only after the confirmation is accepted", async () => {
    const onRevoke = vi.fn().mockResolvedValue(true);
    const user = userEvent.setup();
    render(
      <table>
        <tbody>
          <ApiKeyRow entry={entry} onRevoke={onRevoke} revoking={false} />
        </tbody>
      </table>,
    );

    await user.click(
      screen.getByRole("button", { name: "Revoke API key deploy-agent" }),
    );
    const dialog = await screen.findByRole("alertdialog");
    await user.click(
      within(dialog).getAllByRole("button", { name: "Revoke" })[0],
    );

    expect(onRevoke).toHaveBeenCalledWith(entry);
  });

  it("cancel closes the dialog without revoking", async () => {
    const onRevoke = vi.fn();
    const user = userEvent.setup();
    render(
      <table>
        <tbody>
          <ApiKeyRow entry={entry} onRevoke={onRevoke} revoking={false} />
        </tbody>
      </table>,
    );

    await user.click(
      screen.getByRole("button", { name: "Revoke API key deploy-agent" }),
    );
    await screen.findByRole("alertdialog");
    await user.click(screen.getByRole("button", { name: "Cancel" }));

    expect(onRevoke).not.toHaveBeenCalled();
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
  });

  it("disables the row control while this row is revoking", () => {
    render(
      <table>
        <tbody>
          <ApiKeyRow entry={entry} onRevoke={vi.fn()} revoking={true} />
        </tbody>
      </table>,
    );
    expect(
      screen.getByRole("button", { name: "Revoke API key deploy-agent" }),
    ).toBeDisabled();
  });

  it("names the revoke control after the key (w4/084)", () => {
    render(
      <table>
        <tbody>
          <ApiKeyRow entry={entry} onRevoke={vi.fn()} revoking={false} />
        </tbody>
      </table>,
    );
    expect(
      screen.getByRole("button", { name: "Revoke API key deploy-agent" }),
    ).toBeInTheDocument();
  });
});

describe("ApiKeyRow — permissions summary and gear (w9/m496)", () => {
  function renderRow(permissions: ApiKeyView["permissions"]) {
    return render(
      <table>
        <tbody>
          <ApiKeyRow
            entry={{ ...entry, permissions }}
            onRevoke={vi.fn()}
            revoking={false}
          />
        </tbody>
      </table>,
    );
  }

  /** The permissions cell: the row's second, after the name. */
  function permissionsCell(container: HTMLElement) {
    return container.querySelectorAll("td")[2];
  }

  it.each<[ApiKeyView["permissions"], string]>([
    [{ all: true, grants: [] }, "All"],
    [
      {
        all: false,
        grants: [
          { permission: "services", level: "read" },
          { permission: "git", level: "read" },
        ],
      },
      "Read only2 permissions",
    ],
    [{ all: false, grants: [] }, "No permissions"],
    [
      {
        all: false,
        grants: [
          { permission: "services", level: "read_write" },
          { permission: "services_env", level: "read" },
          { permission: "git", level: "read" },
        ],
      },
      "Custom3 permissions",
    ],
    [
      {
        all: false,
        grants: [{ permission: "deploys_run", level: "run" }],
      },
      "Custom1 permission",
    ],
  ])("summarizes %j as %s", (permissions, summary) => {
    const { container } = renderRow(permissions);
    expect(permissionsCell(container)).toHaveTextContent(summary, {
      normalizeWhitespace: true,
    });
  });

  it("puts a gear named after the key beside the summary", () => {
    const { container } = renderRow({ all: true, grants: [] });
    expect(
      within(permissionsCell(container)).getByRole("button", {
        name: "Change permissions for deploy-agent",
      }),
    ).toBeInTheDocument();
  });
});
