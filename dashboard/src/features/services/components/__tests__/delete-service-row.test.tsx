import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { DeleteServiceRow } from "@/features/services/components/delete-service-row";
import type { ServiceView } from "@/features/services/types";
import { useAdminOnlyActions } from "@/features/capabilities/hooks/use-admin-only-actions";
import {
  ADMIN_ONLY_REASON,
  ROLE_REASON,
  adminOnlyAs,
} from "@/test/mocks/admin-only";

const mockNavigate = vi.fn();
vi.mock("@tanstack/react-router", () => ({
  useNavigate: () => mockNavigate,
}));

const remove = vi.fn();
vi.mock("@/features/services/hooks/use-delete-service", () => ({
  useDeleteService: () => ({ remove, deleting: false }),
}));

function svc(overrides: Partial<ServiceView> = {}): ServiceView {
  return {
    id: "web",
    name: "web",
    slug: null,
    type: "web_service",
    suspended: false,
    phase: "Running",
    url: "https://web.onbex.co",
    internalAddress: null,
    createdAt: null,
    sshAddress: null,
    replicas: 1,
    revision: "r1",
    plan: "starter",
    schedule: null,
    command: null,
    runs: [],
    repo: null,
    branch: null,
    rootDir: null,
    runtime: null,
    builder: null,
    buildCommand: null,
    startCommand: null,
    dockerfilePath: null,
    dockerContext: null,
    registryCredentialId: null,
    buildFilter: null,
    autoDeploy: null,
    autoDeployTrigger: null,
    notifyOnFail: null,
    notificationsToSend: null,
    healthCheckPath: null,
    preDeployCommand: null,
    renderSubdomainPolicy: null,
    publishPath: null,
    routes: [],
    headers: [],
    ipAllowList: null,
    ipAllowListEntries: null,
    maintenanceMode: null,
    outboundIps: null,
    ...overrides,
  };
}

// Render's live guard: the full "sudo delete <type words> <name>" phrase
// (docs/render-artifacts/protected-environments.md), typed into an input
// labeled "Sudo Command" — the prompt itself is body copy, not the label.
const PHRASE = "sudo delete web service web";

beforeEach(() => {
  mockNavigate.mockReset();
  remove.mockReset();
  remove.mockResolvedValue({ status: "success" });
  adminOnlyAs("admin");
});

// w4/724: Render lets only an Admin delete a protected environment's service.
// The card had no gate at all, so a Developer there typed the phrase, read
// "Forbidden" and was left in the dialog; now the button says why first.
describe("DeleteServiceRow — the service's delete decision (w4/724)", () => {
  it.each([
    ["a Developer in a protected environment", "developer", ADMIN_ONLY_REASON],
    ["a Viewer", "viewer", ROLE_REASON],
  ] as const)(
    "disables Delete for %s with the reason, and opens nothing",
    async (_who, caller, reason) => {
      adminOnlyAs(caller);
      const user = userEvent.setup();
      render(<DeleteServiceRow service={svc()} />);
      expect(useAdminOnlyActions).toHaveBeenCalledWith("service", "web");

      const button = screen.getByRole("button", { name: "Delete Web Service" });
      expect(button).toBeDisabled();
      await user.hover(button.parentElement!);
      expect(await screen.findByRole("tooltip")).toHaveTextContent(reason);
      await user.click(button);
      expect(screen.queryByRole("alertdialog")).toBeNull();
      expect(remove).not.toHaveBeenCalled();
    },
  );

  it("keeps Delete for an Admin, and for anyone outside a protected environment", () => {
    render(<DeleteServiceRow service={svc()} />);
    expect(
      screen.getByRole("button", { name: "Delete Web Service" }),
    ).toBeEnabled();
  });
});

describe("DeleteServiceRow — sudo type-to-confirm danger zone (w5/m14)", () => {
  it("opens the confirm dialog and keeps confirm disabled until the sudo phrase matches", async () => {
    const user = userEvent.setup();
    render(<DeleteServiceRow service={svc()} />);

    await user.click(
      screen.getByRole("button", { name: "Delete Web Service" }),
    );

    const dialog = await screen.findByRole("alertdialog");
    const confirm = within(dialog).getByRole("button", {
      name: "Delete Web Service",
    });
    expect(confirm).toBeDisabled(); // nothing typed yet

    // The exact phrase is shown as body copy, not as the input's label.
    expect(within(dialog).getByText(PHRASE)).toBeInTheDocument();

    const input = within(dialog).getByLabelText("Sudo Command");
    await user.type(input, PHRASE.slice(0, -1));
    expect(confirm).toBeDisabled();
    expect(remove).not.toHaveBeenCalled();

    await user.type(input, PHRASE.slice(-1));
    expect(confirm).toBeEnabled();
  });

  it("a typo is a no-op, not a destroyed service", async () => {
    const user = userEvent.setup();
    render(<DeleteServiceRow service={svc()} />);

    await user.click(
      screen.getByRole("button", { name: "Delete Web Service" }),
    );
    const dialog = await screen.findByRole("alertdialog");
    await user.type(
      within(dialog).getByLabelText("Sudo Command"),
      `${PHRASE}x`,
    );

    const confirm = within(dialog).getByRole("button", {
      name: "Delete Web Service",
    });
    expect(confirm).toBeDisabled();
    await user.click(confirm);
    expect(remove).not.toHaveBeenCalled();
  });

  it("sets extra spaces aside, as Render's dialog does (w1/294)", async () => {
    const user = userEvent.setup();
    render(<DeleteServiceRow service={svc()} />);
    await user.click(
      screen.getByRole("button", { name: "Delete Web Service" }),
    );
    const dialog = await screen.findByRole("alertdialog");
    await user.type(
      within(dialog).getByLabelText("Sudo Command"),
      ` ${PHRASE.replace(" ", "  ")} `,
    );
    await user.click(
      within(dialog).getByRole("button", { name: "Delete Web Service" }),
    );
    expect(remove).toHaveBeenCalledWith("web", "web", undefined);
  });

  it("on an exact match, deletes and redirects to the services list", async () => {
    const user = userEvent.setup();
    render(<DeleteServiceRow service={svc()} />);

    await user.click(
      screen.getByRole("button", { name: "Delete Web Service" }),
    );
    const dialog = await screen.findByRole("alertdialog");
    await user.type(within(dialog).getByLabelText("Sudo Command"), PHRASE);
    await user.click(
      within(dialog).getByRole("button", { name: "Delete Web Service" }),
    );

    expect(remove).toHaveBeenCalledWith("web", "web", undefined);
    expect(mockNavigate).toHaveBeenCalledWith({
      to: "/",
      replace: true,
      ignoreBlocker: true,
    });
  });

  it("builds the phrase from Render's type words and the service name (bare name is not enough)", async () => {
    const user = userEvent.setup();
    render(
      <DeleteServiceRow
        service={svc({ id: "stable-id", name: "Customer API" })}
      />,
    );

    await user.click(
      screen.getByRole("button", { name: "Delete Web Service" }),
    );
    const dialog = await screen.findByRole("alertdialog");
    const input = within(dialog).getByLabelText("Sudo Command");
    const confirm = within(dialog).getByRole("button", {
      name: "Delete Web Service",
    });
    await user.type(input, "Customer API");
    expect(confirm).toBeDisabled();
    await user.clear(input);
    await user.type(input, "sudo delete web service Customer API");
    await user.click(confirm);

    expect(remove).toHaveBeenCalledWith("stable-id", "Customer API", undefined);
  });

  it("names non-web types with their own Render type words", async () => {
    const user = userEvent.setup();
    render(
      <DeleteServiceRow
        service={svc({ id: "rep", name: "reporter", type: "cron_job" })}
      />,
    );

    await user.click(screen.getByRole("button", { name: "Delete Cron Job" }));
    const dialog = await screen.findByRole("alertdialog");
    expect(
      within(dialog).getByRole("heading", { name: "Delete Cron Job" }),
    ).toBeInTheDocument();
    expect(
      within(dialog).getByText("sudo delete cron job reporter"),
    ).toBeInTheDocument();
    expect(
      within(dialog).getByText(
        "Are you sure you want to delete this cron job?",
      ),
    ).toBeInTheDocument();
  });

  it("stays put when the delete fails, and says why in the dialog", async () => {
    remove.mockResolvedValue({
      status: "error",
      message: "Unable to fully delete the service. Try again?",
    });
    const user = userEvent.setup();
    render(<DeleteServiceRow service={svc()} />);

    await user.click(
      screen.getByRole("button", { name: "Delete Web Service" }),
    );
    const dialog = await screen.findByRole("alertdialog");
    await user.type(within(dialog).getByLabelText("Sudo Command"), PHRASE);
    await user.click(
      within(dialog).getByRole("button", { name: "Delete Web Service" }),
    );

    expect(remove).toHaveBeenCalledWith("web", "web", undefined);
    expect(mockNavigate).not.toHaveBeenCalled();
    // Render shows the failure in its dialog, which stays open to retry.
    expect(within(dialog).getByRole("alert")).toHaveTextContent(
      "Unable to fully delete the service. Try again?",
    );
    expect(screen.getByRole("alertdialog")).toBe(dialog);
  });

  it("opens the service's project after the delete, as Render does", async () => {
    const user = userEvent.setup();
    render(<DeleteServiceRow service={svc({ projectId: "prj-1" })} />);

    await user.click(
      screen.getByRole("button", { name: "Delete Web Service" }),
    );
    const dialog = await screen.findByRole("alertdialog");
    await user.type(within(dialog).getByLabelText("Sudo Command"), PHRASE);
    await user.click(
      within(dialog).getByRole("button", { name: "Delete Web Service" }),
    );

    expect(mockNavigate).toHaveBeenCalledWith({
      to: "/project/$projectId",
      params: { projectId: "prj-1" },
      replace: true,
      ignoreBlocker: true,
    });
  });

  it("reads Render's title and two sentences, naming the service", async () => {
    const user = userEvent.setup();
    render(<DeleteServiceRow service={svc({ name: "Customer API" })} />);

    await user.click(
      screen.getByRole("button", { name: "Delete Web Service" }),
    );
    const dialog = await screen.findByRole("alertdialog");
    expect(
      within(dialog).getByRole("heading", { name: "Delete Web Service" }),
    ).toBeInTheDocument();
    expect(dialog).toHaveTextContent(
      "All resources for Customer API will stop working immediately. This action cannot be undone.",
    );
    expect(within(dialog).getByText("Customer API").tagName).toBe("STRONG");
    expect(
      within(dialog).getByText(
        "Are you sure you want to delete this web service?",
      ),
    ).toBeInTheDocument();
  });

  it("requires the backend's exact protected-environment phrase before retrying", async () => {
    remove
      .mockResolvedValueOnce({
        status: "confirmation_required",
        confirmation: "sudo delete service web",
      })
      .mockResolvedValueOnce({ status: "success" });
    const user = userEvent.setup();
    render(<DeleteServiceRow service={svc()} />);

    await user.click(
      screen.getByRole("button", { name: "Delete Web Service" }),
    );
    const dialog = await screen.findByRole("alertdialog");
    await user.type(within(dialog).getByLabelText("Sudo Command"), PHRASE);
    await user.click(
      within(dialog).getByRole("button", { name: "Delete Web Service" }),
    );

    expect(remove).toHaveBeenNthCalledWith(1, "web", "web", undefined);
    expect(mockNavigate).not.toHaveBeenCalled();

    // The dialog now shows the backend's authoritative phrase as body copy.
    expect(
      within(dialog).getByText("sudo delete service web"),
    ).toBeInTheDocument();
    const protectedInput = within(dialog).getByLabelText("Sudo Command");
    const confirm = within(dialog).getByRole("button", {
      name: "Delete Web Service",
    });
    await user.type(protectedInput, "sudo delete service we");
    expect(confirm).toBeDisabled();
    await user.type(protectedInput, "b");
    expect(confirm).toBeEnabled();
    await user.click(confirm);

    expect(remove).toHaveBeenNthCalledWith(
      2,
      "web",
      "web",
      "sudo delete service web",
    );
    expect(mockNavigate).toHaveBeenCalledWith({
      to: "/",
      replace: true,
      ignoreBlocker: true,
    });
  });
});
