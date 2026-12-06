import { describe, expect, it, vi } from "vitest";
import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { DeployTriggerValue } from "@/features/deploys/components/deploy-trigger";
import type { DeployView } from "@/features/deploys/hooks/use-deploy";
import { stubGravatar } from "@/test/gravatar";
import i18n, { switchLanguage } from "@/i18n/init";
import { SUPPORTED_LANGUAGES } from "@/i18n/config";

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

type TriggerFields = Pick<
  DeployView,
  "trigger" | "rollbackOf" | "triggerUser" | "triggerType" | "triggerUserAgent"
>;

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

// w1/m805: a deploy an API key or token opened (Render's triggerDetails.type
// "api") says which client sent it, "Deployed via <client>", or "via API"
// when none was recorded, and its rollback reads "Rolled back via …".
describe("DeployTriggerValue for an API deploy", () => {
  const cli = "render-cli/2.1.0 (darwin; arm64)";
  const api = (over: Partial<TriggerFields>) =>
    value({ triggerType: "api", ...over });
  const me = { email: "me@example.com", avatarURL: null };

  const said = async () => {
    await userEvent.hover(screen.getByTestId("deploy-trigger-user"));
    return (await screen.findByRole("tooltip")).textContent;
  };

  it("names the client someone else's deploy came from", async () => {
    api({ trigger: "api", triggerUser: bob, triggerUserAgent: cli });
    expect(await said()).toBe(`Deployed via ${cli}`);
  });

  it("says via API when no client was recorded", async () => {
    api({ trigger: "api", triggerUser: bob, triggerUserAgent: null });
    expect(await said()).toBe("Deployed via API");
  });

  it("names the client of a GraphQL deploy a key made, not the dashboard", async () => {
    api({
      trigger: "manual",
      triggerUser: bob,
      triggerUserAgent: "curl/8.7.1",
    });
    expect(await said()).toBe("Deployed via curl/8.7.1");
  });

  it("says rolled back via the client, or via API, for a key's rollback", async () => {
    const { unmount } = api({
      trigger: "rollback",
      rollbackOf: "dep-0",
      triggerUser: bob,
      triggerUserAgent: cli,
    });
    expect(await said()).toBe(`Rolled back via ${cli}`);
    unmount();
    api({ trigger: "rollback", rollbackOf: "dep-0", triggerUser: bob });
    expect(await said()).toBe("Rolled back via API");
  });

  it("keeps a dashboard rollback and a manual deploy via Dashboard", async () => {
    const { unmount } = value({
      trigger: "rollback",
      rollbackOf: "dep-0",
      triggerType: "rollback",
      triggerUser: bob,
    });
    expect(await said()).toBe("Rolled back via Dashboard");
    unmount();
    value({ trigger: "manual", triggerType: "manual", triggerUser: bob });
    expect(await said()).toBe("Manually deployed via Dashboard");
  });

  it("says 'by you' for the viewer's own, naming the client on one line", () => {
    const cases: [Partial<TriggerFields>, string][] = [
      [{ trigger: "api", triggerUserAgent: cli }, `Deployed by you via ${cli}`],
      [{ trigger: "api" }, "Deployed by you via API"],
      [
        { trigger: "rollback", rollbackOf: "dep-0", triggerUserAgent: cli },
        `Rolled back by you via ${cli}`,
      ],
      [
        { trigger: "rollback", rollbackOf: "dep-0" },
        "Rolled back by you via API",
      ],
    ];
    for (const [over, words] of cases) {
      const { container, unmount } = api({ triggerUser: me, ...over });
      expect(container).toHaveTextContent(words, {
        normalizeWhitespace: false,
      });
      // A client's name can run long: one line, cut, its words in the title.
      const line = container.querySelector(".truncate");
      expect(line === null).toBe(!over.triggerUserAgent);
      if (line) expect(line).toHaveAttribute("title", words);
      unmount();
    }
  });

  it("shows the client as the label when nobody is named", () => {
    const cases: [Partial<TriggerFields>, string][] = [
      [{ trigger: "api", triggerUserAgent: cli }, cli],
      [{ trigger: "api" }, "API Deploy"],
      [
        { trigger: "rollback", rollbackOf: "dep-0", triggerUserAgent: cli },
        cli,
      ],
      [{ trigger: "rollback", rollbackOf: "dep-0" }, "Rollback to dep-0"],
    ];
    for (const [over, label] of cases) {
      const { container, unmount } = api(over);
      expect(container.textContent).toBe(label);
      expect(
        container.querySelector(".truncate")?.getAttribute("title") ?? null,
      ).toBe(over.triggerUserAgent ? label : null);
      unmount();
    }
  });

  it("wraps a long client in the tooltip rather than running off the page", async () => {
    const long = `bex-ci/${"x".repeat(300)}`;
    api({ trigger: "api", triggerUser: bob, triggerUserAgent: long });
    await userEvent.hover(screen.getByTestId("deploy-trigger-user"));
    const tip = await screen.findByRole("tooltip");
    const content = tip.closest('[data-slot="tooltip-content"]');
    expect(content).toHaveClass("wrap-anywhere");
    expect(tip).toHaveTextContent(`Deployed via ${long}`);
  });

  it("reads in every language, keeping the client literal", async () => {
    const english: string[] = [];
    try {
      for (const lang of SUPPORTED_LANGUAGES) {
        await act(async () => {
          await switchLanguage(lang);
        });
        const words = [
          { trigger: "api", triggerUser: me, triggerUserAgent: "curl/8.7.1" },
          { trigger: "rollback", rollbackOf: "dep-0", triggerUser: me },
          {
            trigger: "rollback",
            rollbackOf: "dep-0",
            triggerUser: me,
            triggerUserAgent: "curl/8.7.1",
          },
        ].map((over) => {
          const { container, unmount } = api(over);
          const text = container.textContent ?? "";
          unmount();
          return text;
        });
        for (const [i, text] of words.entries()) {
          expect(text).not.toContain("{client}");
          if (i !== 1) expect(text).toContain("curl/8.7.1");
          if (lang === "en") english[i] = text;
          else expect(text, `${lang} #${i}`).not.toBe(english[i]);
        }
      }
    } finally {
      await act(async () => {
        await i18n.changeLanguage("en");
      });
    }
  });
});
