import { beforeEach, describe, expect, it, vi } from "vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { toast } from "sonner";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { FocusKeeper } from "@/common/components/focus-keeper";
import { mockCapabilities } from "@/test/mocks/capabilities";
import { codedGraphQLError } from "@/test/mocks/apollo";
import { press } from "@/test/press";
import { AgentSecretsCard } from "@/features/agent-environment/components/agent-secrets-card";
import type { UseAgentSecretsResult } from "@/features/agent-environment/hooks/use-agent-secrets";
import type { AgentSecretView } from "@/features/agent-environment/lib/secrets";

const hook = vi.hoisted(() => ({
  current: null as unknown as UseAgentSecretsResult,
}));

vi.mock("@/features/agent-environment/hooks/use-agent-secrets", () => ({
  useAgentSecrets: () => hook.current,
}));

vi.mock("sonner", () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

// The repo scope's picker offers the workspace's connected repositories.
vi.mock("@/features/services/hooks/use-repos", () => ({
  useRepos: () => ({
    repos: [{ fullName: "acme/api" }, { fullName: "acme/web" }],
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
}));

const HELP =
  "Saving an existing name replaces its value. Sessions pick up changes from their next turn.";
const READ_ONLY =
  "Only workspace admins can add, change or delete agent secrets.";

const STRIPE_KEY: AgentSecretView = {
  name: "STRIPE_KEY",
  scope: "explicit",
  repo: null,
};

function setup(secrets: AgentSecretView[] = [STRIPE_KEY], loading = false) {
  const set = vi.fn(async () => undefined);
  const remove = vi.fn(async () => undefined);
  hook.current = {
    secrets,
    loading,
    error: undefined,
    refetch: vi.fn(async () => undefined),
    set,
    remove,
    saving: false,
  };
  render(<AgentSecretsCard ownerId="tea-1" />);
  return { set, remove, user: userEvent.setup() };
}

const nameField = () => screen.getByLabelText("Secret name");
const valueField = () => screen.getByLabelText("Secret value");
const save = () => screen.getByRole("button", { name: "Save" });
const scopePicker = () => screen.getByRole("combobox", { name: "Scope" });

async function pickScope(
  user: ReturnType<typeof userEvent.setup>,
  option: string,
) {
  await user.click(scopePicker());
  await user.click(await screen.findByRole("option", { name: option }));
}

/**
 * The sizing classes of each item in a form row: a fixed width, a minimum
 * one, flex-1. The primitives' own defaults (min-w-0, w-full, w-fit) are what
 * those override, so they are left out, as is the scope picker's native
 * <select>, which Radix positions out of the flow.
 */
function rowWidths(row: Element): string[] {
  const items = [...row.children].filter((child) => child.tagName !== "SELECT");
  return items.map((child) =>
    child.className
      .split(/\s+/)
      .filter(
        (c) => (/^(min-)?w-\d+$/.test(c) && c !== "min-w-0") || c === "flex-1",
      )
      .sort()
      .join(" "),
  );
}

describe("AgentSecretsCard (ADR098)", () => {
  beforeEach(() => {
    vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
    vi.mocked(toast.success).mockClear();
  });

  it("renders the skeleton while loading", () => {
    setup([], true);
    expect(screen.getByTestId("agent-secrets-skeleton")).toBeInTheDocument();
  });

  // The header is static copy: the skeleton renders it, so it sits where the
  // ready card puts it instead of two bars of a different height.
  it("keeps the static header while loading", () => {
    setup([], true);
    const skeleton = screen.getByTestId("agent-secrets-skeleton");
    expect(skeleton).toHaveTextContent("Agent secrets");
    expect(skeleton.querySelector("[data-slot=card-title]")).not.toBeNull();
    expect(
      skeleton.querySelector("[data-slot=card-description]"),
    ).not.toBeNull();
  });

  // The help line wraps on narrow screens: the skeleton reserves it as real
  // text, both variants in one cell while the role is unknown, so the loaded
  // card doesn't grow.
  it("reserves the help line as text at its taller variant", () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ loading: true, loaded: false, canManage: false }),
    );
    setup([], true);
    const help = screen.getByTestId("secrets-help-skeleton");
    expect(help).toHaveClass("grid", "text-xs");
    expect(help).toHaveAttribute("aria-hidden");
    const [admin, member] = Array.from(help.children);
    expect(admin).toHaveClass("col-start-1", "row-start-1");
    expect(member).toHaveClass("invisible", "col-start-1", "row-start-1");
    expect(admin).toHaveTextContent(HELP);
    expect(member).toHaveTextContent(READ_ONLY);
  });

  // w7/094: once the role is known, only the line the card will show.
  it.each([
    ["an admin", true, HELP],
    ["a member", false, READ_ONLY],
  ])(
    "reserves only %s's help line once the role is known",
    (_, canManage, line) => {
      vi.mocked(useCapabilities).mockReturnValue(
        mockCapabilities({ canManage }),
      );
      setup([], true);
      const help = screen.getByTestId("secrets-help-skeleton");
      expect(help.children).toHaveLength(1);
      expect(help).toHaveTextContent(line);
      cleanup();

      setup([]);
      expect(screen.getByText(line)).toBeInTheDocument();
    },
  );

  it("lists names only and saves a masked value, then empties the field", async () => {
    const { user, set } = setup();
    expect(screen.getByText("STRIPE_KEY")).toBeInTheDocument();
    expect(valueField()).toHaveAttribute("type", "password");
    expect(valueField()).toHaveAttribute("autocomplete", "new-password");
    await user.type(nameField(), "SENTRY_DSN");
    await user.type(valueField(), "https://secret@sentry.example/1");
    await user.click(save());
    // A new secret without a picked scope takes the server's default
    // (workspace), which the form showed.
    expect(scopePicker()).toHaveTextContent("All sessions");
    expect(set).toHaveBeenCalledWith("SENTRY_DSN", {
      value: "https://secret@sentry.example/1",
      scope: undefined,
      repo: undefined,
    });
    expect(toast.success).toHaveBeenCalledWith("Saved SENTRY_DSN");
    expect(valueField()).toHaveValue("");
    expect(nameField()).toHaveValue("");
  });

  // Save stays off while the form is empty (w3-routine/391).
  it("puts the keyboard in the name field for the next secret once saved", async () => {
    const { user } = setup();
    render(<FocusKeeper />);
    await user.type(nameField(), "SENTRY_DSN");
    await user.type(valueField(), "v");
    await press(user, save());
    await waitFor(() => expect(nameField()).toHaveFocus());
    expect(nameField()).toHaveValue("");
    expect(save()).toBeDisabled();
  });

  it("refuses reserved and malformed names before saving", async () => {
    const { user, set } = setup([]);
    expect(screen.getByText("No agent secrets yet.")).toBeInTheDocument();
    await user.type(nameField(), "BEX_AGENT_PROMPT");
    await user.type(valueField(), "x");
    expect(screen.getByRole("alert")).toHaveTextContent(
      "bex sets this environment variable itself",
    );
    expect(nameField()).toHaveAccessibleDescription(
      /^bex sets this environment variable itself/,
    );
    expect(valueField()).not.toHaveAccessibleDescription();
    expect(save()).toBeDisabled();
    await user.clear(nameField());
    await user.type(nameField(), "has-dash");
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Use letters, digits and _",
    );
    expect(set).not.toHaveBeenCalled();
  });

  // w3-routine/392, 397: the line says the name's reason first; each field
  // reads its own, whichever the line says.
  it("says in each field what is wrong with it", async () => {
    const { user } = setup([]);
    const tooLong = "A value can be at most 32 KiB.";
    fireEvent.change(valueField(), {
      target: { value: "x".repeat(33 * 1024) },
    });
    expect(screen.getByRole("alert")).toHaveTextContent(tooLong);
    expect(valueField()).toHaveAccessibleDescription(tooLong);

    await user.type(nameField(), "has-dash");
    expect(nameField()).toHaveAccessibleDescription(
      "Use letters, digits and _, starting with a letter or _ (at most 128).",
    );
    expect(valueField()).toHaveAccessibleDescription(tooLong);
    expect(screen.getByText(tooLong)).not.toBeVisible();

    const notARepo = "Enter the repository as owner/name.";
    await pickScope(user, "One repository");
    const repo = screen.getByRole("combobox", { name: "Repository" });
    await user.type(repo, "acme");
    expect(repo).toBeInvalid();
    expect(repo).toHaveAccessibleDescription(notARepo);
    expect(screen.getByText(notARepo)).not.toBeVisible();
  });

  it("maps a server limit refusal", async () => {
    const { user, set } = setup();
    set.mockRejectedValueOnce(codedGraphQLError("AGENT_SECRET_LIMIT_EXCEEDED"));
    await user.type(nameField(), "ANOTHER");
    await user.type(valueField(), "v");
    await user.click(save());
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "reached the limit",
    );
  });

  it("deletes after confirmation", async () => {
    const { user, remove } = setup();
    await user.click(screen.getByRole("button", { name: "Delete STRIPE_KEY" }));
    await user.click(screen.getByRole("button", { name: "Delete secret" }));
    expect(remove).toHaveBeenCalledWith("STRIPE_KEY");
  });

  it("is read-only for a member without can_manage", () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "DEVELOPER", canManage: false }),
    );
    setup();
    expect(screen.getByText("STRIPE_KEY")).toBeInTheDocument();
    expect(nameField()).toBeDisabled();
    expect(valueField()).toBeDisabled();
    expect(save()).toBeDisabled();
    expect(scopePicker()).toBeDisabled();
    expect(screen.getByTestId("agent-secret-scope")).toHaveTextContent(
      "Only when selected",
    );
    expect(
      screen.queryByRole("button", { name: "Delete STRIPE_KEY" }),
    ).toBeNull();
    expect(
      screen.queryByRole("button", { name: "Edit STRIPE_KEY" }),
    ).toBeNull();
    expect(
      screen.getByText(
        "Only workspace admins can add, change or delete agent secrets.",
      ),
    ).toBeInTheDocument();
  });
  // ADR098 D9: each row says which sessions receive the secret.
  it("shows each secret's scope", () => {
    setup([
      { name: "ORG_TOKEN", scope: "workspace", repo: null },
      { name: "API_DEPLOY_KEY", scope: "repo", repo: "acme/api" },
      STRIPE_KEY,
    ]);
    const badges = screen
      .getAllByTestId("agent-secret-scope")
      .map((badge) => badge.textContent);
    expect(badges).toEqual([
      "All sessions",
      "Repository: acme/api",
      "Only when selected",
    ]);
  });

  it("saves a new secret with a picked scope and repository", async () => {
    const { user, set } = setup([]);
    await user.type(nameField(), "API_DEPLOY_KEY");
    await user.type(valueField(), "k-1");
    await pickScope(user, "One repository");
    expect(save()).toBeDisabled();
    const repo = screen.getByRole("combobox", { name: "Repository" });
    expect(repo).toBeValid();
    await user.type(repo, "acme");
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Enter the repository as owner/name.",
    );
    expect(repo).toBeInvalid();
    expect(repo).toHaveAccessibleDescription(
      "Enter the repository as owner/name.",
    );
    expect(save()).toBeDisabled();
    await user.type(repo, "/api");
    expect(repo).toBeValid();
    expect(repo).not.toHaveAccessibleDescription();
    await user.click(save());
    expect(set).toHaveBeenCalledWith("API_DEPLOY_KEY", {
      value: "k-1",
      scope: "repo",
      repo: "acme/api",
    });
  });

  // Changing only the scope never asks for the value again: the write omits
  // it and the server keeps the stored one.
  it("changes an existing secret's scope without its value", async () => {
    const { user, set } = setup([
      STRIPE_KEY,
      { name: "ORG_TOKEN", scope: "workspace", repo: null },
    ]);
    await user.click(screen.getByRole("button", { name: "Edit STRIPE_KEY" }));
    expect(nameField()).toHaveValue("STRIPE_KEY");
    expect(valueField()).toHaveValue("");
    expect(valueField()).toHaveAttribute("placeholder", "Keep current value");
    expect(scopePicker()).toHaveTextContent("Only when selected");
    // Nothing changed yet, so there is nothing to save.
    expect(save()).toBeDisabled();
    await pickScope(user, "All sessions");
    await user.click(save());
    expect(set).toHaveBeenCalledWith("STRIPE_KEY", {
      value: undefined,
      scope: "workspace",
      repo: undefined,
    });
    expect(toast.success).toHaveBeenCalledWith("Saved STRIPE_KEY");
    expect(nameField()).toHaveValue("");
  });

  // Rotating by typing an existing name keeps that secret's scope: the form
  // shows it and the write leaves it out.
  it("keeps an existing secret's scope when only its value is rotated", async () => {
    const { user, set } = setup([
      { name: "API_DEPLOY_KEY", scope: "repo", repo: "acme/api" },
    ]);
    await user.type(nameField(), "API_DEPLOY_KEY");
    expect(scopePicker()).toHaveTextContent("One repository");
    expect(screen.getByRole("combobox", { name: "Repository" })).toHaveValue(
      "acme/api",
    );
    await user.type(valueField(), "k-2");
    await user.click(save());
    expect(set).toHaveBeenCalledWith("API_DEPLOY_KEY", {
      value: "k-2",
      scope: undefined,
      repo: undefined,
    });
  });

  it("maps a server scope refusal", async () => {
    const { user, set } = setup();
    set.mockRejectedValueOnce(codedGraphQLError("AGENT_SECRET_SCOPE_INVALID"));
    await user.click(screen.getByRole("button", { name: "Edit STRIPE_KEY" }));
    await pickScope(user, "All sessions");
    await user.click(save());
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Enter the repository as owner/name.",
    );
  });

  // The skeleton previews the ready form row for row: name and value, then
  // the scope picker and Save, at the same widths.
  it("draws the form rows at the ready card's widths", () => {
    setup([], true);
    const skeletonRows = [
      ...screen
        .getByTestId("agent-secrets-skeleton")
        .querySelectorAll(".border-t > .flex"),
    ].map(rowWidths);
    cleanup();
    setup([]);
    const readyRows = [
      ...screen
        .getByTestId("agent-secrets-card")
        .querySelectorAll("form > .flex"),
    ].map(rowWidths);
    expect(readyRows).toEqual([
      ["w-48", "flex-1 min-w-48"],
      // The scope picker, then Save at its label's width (4rem).
      ["w-44", ""],
    ]);
    expect(skeletonRows).toEqual([
      ["w-48", "flex-1 min-w-48"],
      ["w-44", "w-16"],
    ]);
  });
});
