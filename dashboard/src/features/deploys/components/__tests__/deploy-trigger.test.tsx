import { describe, expect, it, vi } from "vitest";
import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { DeployTriggerValue } from "@/features/deploys/components/deploy-trigger";
import type { DeployView } from "@/features/deploys/hooks/use-deploy";
import { stubGravatar } from "@/test/gravatar";

// w1/m756: the deploy page's Trigger fact names who triggered the deploy, in
// Render's three forms: someone else (avatar, email, what they did in a
// tooltip), the viewer ("… by you …"), and nobody (the trigger's label).

vi.mock("@/config/config", () => ({
  config: { apiBaseUrl: "https://api.bex.test" },
}));

const viewer = { email: "me@example.com" };
vi.mock("@tanstack/react-router", () => ({
  useRouteContext: () => ({
    session: { identity: { traits: { email: viewer.email } } },
  }),
}));

const gravatar = stubGravatar();

type TriggerFields = Pick<DeployView, "trigger" | "rollbackOf" | "triggerUser">;

function value(over: Partial<TriggerFields> = {}) {
  return render(
    <DeployTriggerValue
      deploy={{ trigger: "manual", rollbackOf: "", triggerUser: null, ...over }}
    />,
  );
}

const bob = { email: "bob@example.com", avatarURL: null };
const monogram = (container: HTMLElement) =>
  container.querySelector('[data-slot="monogram"]');

describe("DeployTriggerValue", () => {
  it("shows someone else's upload and email, and what they did on hover", async () => {
    const { container } = value({
      triggerUser: { email: "bob@example.com", avatarURL: "/v1/avatars/b1" },
    });
    const img = screen.getByRole("img", {
      name: "User-uploaded Avatar for bob@example.com",
    });
    expect(img).toHaveAttribute("src", "https://api.bex.test/v1/avatars/b1");
    expect(gravatar.probes).toEqual([]);
    const trigger = screen.getByTestId("deploy-trigger-user");
    expect(trigger).toHaveTextContent(
      "bob@example.comManually deployed via Dashboard",
    );

    await userEvent.hover(trigger);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "Manually deployed via Dashboard",
    );
    expect(monogram(container)).toBeNull();
  });

  it("shows their Gravatar when the email has one", async () => {
    gravatar.answer(true);
    value({ trigger: "api", triggerUser: bob });
    expect(
      await screen.findByRole("img", { name: "Gravatar for bob@example.com" }),
    ).toBeInTheDocument();
    expect(gravatar.probes).toHaveLength(1);
    expect(screen.getByTestId("deploy-trigger-user")).toHaveTextContent(
      "Deployed via API",
    );
  });

  it("shows their monogram when they have no Gravatar, at the same 20 px", async () => {
    const { container } = value({ trigger: "config_change", triggerUser: bob });
    await act(async () => {});
    expect(gravatar.probes).toHaveLength(1);
    const letter = monogram(container);
    expect(letter).toHaveTextContent("B");
    expect(letter).toHaveClass("size-5");
  });

  it("opens the tooltip from the keyboard", async () => {
    value({ rollbackOf: "dep-0", trigger: "rollback", triggerUser: bob });
    await userEvent.tab();
    expect(screen.getByTestId("deploy-trigger-user")).toHaveFocus();
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "Rolled back via Dashboard",
    );
  });

  it("says 'by you' for the viewer's own deploy, with no avatar", () => {
    const { container } = value({
      triggerUser: { email: "Me@Example.com", avatarURL: null },
    });
    expect(container).toHaveTextContent(
      "Manually deployed by you via Dashboard",
    );
    expect(screen.queryByRole("img")).toBeNull();
    expect(monogram(container)).toBeNull();
    expect(gravatar.probes).toEqual([]);
  });

  it("keeps the trigger's label when no person triggered it", () => {
    const cases: [TriggerFields, string][] = [
      [
        { trigger: "new_commit", rollbackOf: "", triggerUser: null },
        "New Commit",
      ],
      // An API key's deploy names no person: the server answers null.
      [{ trigger: "api", rollbackOf: "", triggerUser: null }, "API Deploy"],
      // A trigger Render names nobody for keeps its label even with a user.
      [{ trigger: "restart", rollbackOf: "", triggerUser: bob }, "Restart"],
    ];
    for (const [deploy, label] of cases) {
      const { container, unmount } = value(deploy);
      expect(container).toHaveTextContent(label);
      expect(monogram(container)).toBeNull();
      unmount();
    }
    expect(gravatar.probes).toEqual([]);
  });
});
