import { beforeEach, describe, expect, it, vi } from "vitest";
import { useSyncExternalStore } from "react";
import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { loadSavedValue, replaceSavedValue } from "@/test/env-draft";
import { menuItemIcons } from "@/test/menu-icons";
import { press } from "@/test/press";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";
import { codedGraphQLError } from "@/test/mocks/apollo";
import { usePipelineMinutesExceeded } from "@/features/usage/hooks/use-pipeline-minutes-exceeded";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  useRouterState,
} from "@tanstack/react-router";

const revealEnv = vi.fn();
const revealFile = vi.fn();
const refetchEnv = vi.fn();
const refetchFiles = vi.fn();
const save = vi.fn();
const trigger = vi.fn();
const toastSuccess = vi.fn();
const toastError = vi.fn();
const toastWarning = vi.fn();
// Mutable so individual tests can render the secret-files empty state.
let fileNames: Array<{ id: string; name: string }> = [];
// Mutable so individual tests can flag a key as manifest-managed (w4/m120) or
// hold the keys read open while the flag has not arrived.
let envKeys: Array<{ id: string; key: string; managedBy?: string | null }> = [];
let envKeysLoading = false;
// Mutable so a test can refuse the keys read (w4/m594).
let envKeysError: Error | undefined;

vi.mock("sonner", () => ({
  toast: {
    success: (...a: unknown[]) => toastSuccess(...a),
    error: (...a: unknown[]) => toastError(...a),
    warning: (...a: unknown[]) => toastWarning(...a),
  },
}));

vi.mock("@/features/services/hooks/use-env-vars", () => ({
  useEnvVarKeys: () => ({
    keys: envKeys,
    loading: envKeysLoading,
    error: envKeysError,
    refetch: refetchEnv,
  }),
  useRevealEnvVar: () => revealEnv,
}));

vi.mock("@/features/services/hooks/use-secret-files", () => ({
  useSecretFileNames: () => ({
    names: fileNames,
    loading: false,
    error: undefined,
    refetch: refetchFiles,
  }),
  useRevealSecretFile: () => revealFile,
}));

vi.mock("@/features/services/hooks/use-environment-draft-save", () => ({
  useEnvironmentDraftSave: () => ({ save, saving: false }),
}));

vi.mock("@/features/services/hooks/use-trigger-deploy", () => ({
  useTriggerDeploy: () => ({ trigger, deploying: false }),
}));

const downloadTextFile = vi.hoisted(() => vi.fn());
vi.mock("@/common/lib/download-file", () => ({ downloadTextFile }));

import { useHandedEnvGroupContents } from "@/features/env-groups/hooks/use-handed-env-group-contents";
import { ServiceEnvironmentEditor } from "../service-environment-editor";
import type { SecretFilesAccess } from "@/features/services/lib/service-type";

type EditorService = NonNullable<
  Parameters<typeof ServiceEnvironmentEditor>[0]["service"]
>;

// An image-backed web service: "Save and deploy" is its main choice and the
// menu adds "Save only" (w1/m700).
const IMAGE_SERVICE: EditorService = {
  type: "web_service",
  repo: null,
  imagePath: "docker.io/acme/web:1",
  buildSourceId: null,
  autoDeploy: null,
  suspended: false,
};
// A web service built from its repository with Auto-Deploy on: "Save,
// rebuild, and deploy" leads.
const REPO_SERVICE: EditorService = {
  type: "web_service",
  repo: "https://github.com/acme/web",
  imagePath: null,
  buildSourceId: null,
  autoDeploy: true,
  suspended: false,
};

function renderEditor({
  serviceName,
  service = IMAGE_SERVICE,
  dockerBuild = false,
  secretFilesAccess,
  pageScroll = false,
}: {
  serviceName?: string;
  service?: EditorService | null;
  dockerBuild?: boolean;
  secretFilesAccess?: SecretFilesAccess;
  /** Inside a page's scroller, as the dashboard's pages hold it. */
  pageScroll?: boolean;
} = {}) {
  const root = createRootRoute();
  const editor = () => (
    <ServiceEnvironmentEditor
      serviceId="web"
      serviceName={serviceName}
      service={service}
      dockerBuild={dockerBuild}
      secretFilesAccess={secretFilesAccess}
    />
  );
  const route = createRoute({
    getParentRoute: () => root,
    path: "/",
    component: () =>
      pageScroll ? <div data-page-scroll="">{editor()}</div> : editor(),
  });
  // Where Export → Create environment group lands (w4/m739): it shows the
  // URL and state it was opened with, and the contents handed to it.
  const newGroup = createRoute({
    getParentRoute: () => root,
    path: "/new/env-group",
    component: function HandedVariables() {
      const location = useRouterState({ select: (s) => s.location });
      const handed = useHandedEnvGroupContents();
      return (
        <output aria-label="New Environment Group">
          {JSON.stringify({
            href: location.href,
            state: location.state,
            handed,
          })}
        </output>
      );
    },
  });
  // Where a save that started a deploy lands (w1/208), and a page the owner
  // can leave to.
  const landing = (path: string) =>
    createRoute({
      getParentRoute: () => root,
      path,
      component: function Landing() {
        const location = useRouterState({ select: (s) => s.location });
        return <output aria-label="Landed on">{location.pathname}</output>;
      },
    });
  const router = createRouter({
    routeTree: root.addChildren([
      route,
      newGroup,
      landing("/services/$serviceId/deploys/$deployId"),
      landing("/static/$serviceId/deploys/$deployId"),
      landing("/elsewhere"),
    ]),
    history: createMemoryHistory({ initialEntries: ["/"] }),
    context: { client: {} as never, session: null },
  });
  return { router, ...render(<RouterProvider router={router} />) };
}

const varsCard = () =>
  screen.findByRole("region", { name: "Environment Variables" });
const filesCard = () => screen.findByRole("region", { name: "Secret Files" });
const editVars = async () =>
  within(await varsCard()).getByRole("button", { name: "Edit" });
const editFiles = async () =>
  within(await filesCard()).getByRole("button", { name: "Edit" });
const getEditVars = () =>
  within(
    screen.getByRole("region", { name: "Environment Variables" }),
  ).getByRole("button", { name: "Edit" });
const getEditFiles = () =>
  within(screen.getByRole("region", { name: "Secret Files" })).getByRole(
    "button",
    { name: "Edit" },
  );

beforeEach(() => {
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  fileNames = [{ id: "token.txt", name: "token.txt" }];
  envKeys = [
    { id: "ALPHA", key: "ALPHA", managedBy: "" },
    { id: "BETA", key: "BETA", managedBy: "" },
  ];
  envKeysLoading = false;
  envKeysError = undefined;
  toastSuccess.mockReset();
  toastError.mockReset();
  toastWarning.mockReset();
  revealEnv
    .mockReset()
    .mockImplementation(async (key: string) => `${key}-value`);
  revealFile.mockReset().mockResolvedValue("file-value");
  refetchEnv.mockReset().mockResolvedValue([]);
  refetchFiles.mockReset().mockResolvedValue([]);
  save.mockReset().mockResolvedValue({
    envVarKeys: [],
    secretFileNames: [],
    rolledOut: false,
  });
  trigger.mockReset().mockResolvedValue("dep-1");
  downloadTextFile.mockReset();
});

describe("ServiceEnvironmentEditor", () => {
  // w8/193 keeps a protected service's values to Admins; since w4/m594 the
  // refusal is coded, and the card gives Render's reason, as an environment
  // group's does.
  it("says a refused read of a protected service's values is an Admin's alone", async () => {
    envKeysError = codedGraphQLError("PROTECTED_ENVIRONMENT_ADMIN_REQUIRED");
    renderEditor();
    // Both cards, the variables' and the secret files'.
    expect(
      await screen.findAllByText("This action is limited to admins."),
    ).toHaveLength(2);
    // A denial, not a failed read: no Try again.
    expect(screen.queryByRole("button", { name: /try again/i })).toBeNull();
  });

  it("disables every write entry for a contributor while sensitive reads remain available", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "CONTRIBUTOR", canCreate: false }),
    );
    const user = userEvent.setup();
    renderEditor();

    const edit = await editVars();
    expect(edit).toBeDisabled();
    expect(await editFiles()).toBeDisabled();
    expect(screen.getByRole("button", { name: "Export" })).toBeEnabled();
    expect(
      screen.getAllByRole("button", { name: /^Reveal / })[0],
    ).toBeEnabled();

    await user.hover(edit.parentElement!);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "Your role can’t make this change.",
    );
    await user.click(edit);
    expect(screen.queryByRole("textbox", { name: /Value for / })).toBeNull();
    expect(save).not.toHaveBeenCalled();

    await user.click(screen.getAllByRole("button", { name: /^Reveal / })[0]);
    expect(await screen.findByText("ALPHA-value")).toBeInTheDocument();
  });

  it("keeps can_view_sensitive independent from can_create", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ canViewSensitive: false }),
    );
    const user = userEvent.setup();
    renderEditor();

    expect(await editVars()).toBeEnabled();
    expect(await editFiles()).toBeEnabled();
    expect(screen.getByRole("button", { name: "Export" })).toBeDisabled();
    expect(
      screen
        .getAllByRole("button", { name: /^Reveal / })
        .every((button) => button.hasAttribute("disabled")),
    ).toBe(true);

    await user.click(getEditVars());
    expect(
      screen.getAllByRole("textbox", { name: /Value for / }),
    ).not.toHaveLength(0);
    expect(revealEnv).not.toHaveBeenCalled();
  });

  it("fail-closes edit until capabilities are definitive", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({
        role: null,
        canCreate: false,
        canViewSensitive: false,
        loading: true,
        loaded: false,
      }),
    );
    renderEditor();

    expect(await editVars()).toBeDisabled();
    expect(await editFiles()).toBeDisabled();
    expect(screen.getByRole("button", { name: "Export" })).toBeDisabled();
  });

  it("freezes an already-open draft if create permission is revoked", async () => {
    const user = userEvent.setup();
    renderEditor();
    await user.click(await editVars());
    await user.click(await editFiles());
    await replaceSavedValue(
      user,
      screen.getAllByRole("textbox", { name: /Value for / })[0],
      "pending",
    );

    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "CONTRIBUTOR", canCreate: false }),
    );
    // This last pre-revocation input event schedules the component render that
    // observes the freshly denied capability; all subsequent handlers are the
    // guarded versions.
    await replaceSavedValue(
      user,
      screen.getAllByRole("textbox", { name: /Value for / })[0],
      "x",
    );

    expect(screen.getByRole("status")).toHaveTextContent(
      "Your role can’t make this change.",
    );
    expect(
      screen
        .getAllByRole("textbox", { name: /Value for / })
        .every((input) => input.hasAttribute("disabled")),
    ).toBe(true);
    expect(screen.getByRole("button", { name: "Add variable" })).toBeDisabled();
    expect(
      screen.getByRole("button", { name: "Add secret file" }),
    ).toBeDisabled();
    const vars = await varsCard();
    expect(
      within(vars).getByRole("button", { name: "Save and deploy" }),
    ).toBeDisabled();

    await user.click(
      within(vars).getByRole("button", { name: "Save and deploy" }),
    );
    expect(save).not.toHaveBeenCalled();
    expect(within(vars).getByRole("button", { name: "Cancel" })).toBeEnabled();
  });

  // w4/499: with several rows, every Reveal button names the value it exposes.
  it("names each Reveal button after its row", async () => {
    renderEditor();
    await screen.findAllByText("••••••••••••");
    const names = screen
      .getAllByRole("button", { name: /^Reveal / })
      .map((button) => button.getAttribute("aria-label"));
    expect(names.length).toBeGreaterThan(1);
    expect(new Set(names).size).toBe(names.length);
    expect(names).toContain("Reveal ALPHA");
  });

  it("starts masked and reveals only the requested value", async () => {
    const user = userEvent.setup();
    renderEditor();
    expect(await screen.findAllByText("••••••••••••")).toHaveLength(3);
    expect(
      screen.queryByRole("button", { name: "Delete" }),
    ).not.toBeInTheDocument();

    const alpha = screen.getByText("ALPHA").closest("div");
    await user.click(within(alpha!).getByRole("button", { name: /^Reveal / }));
    expect(await screen.findByText("ALPHA-value")).toBeInTheDocument();
    expect(revealEnv).toHaveBeenCalledTimes(1);
    expect(revealEnv).toHaveBeenCalledWith("ALPHA");
    expect(revealFile).not.toHaveBeenCalled();
  });

  // A secret file IS a file — a PEM key, a service-account JSON, a certificate
  // chain — and Reveal is the one screen where a user can check a secret they
  // cannot see anywhere else. Rendering it with the default `white-space:
  // normal` collapsed every newline, so a 20-line key showed as one run-on
  // line (w4/108). The bytes were always right; only the rendering was not.
  // Env values share this component and have supported line breaks since
  // w2/m95, so the assertion covers the class, not one field.
  it("reveals a multi-line value with its line breaks intact", async () => {
    const user = userEvent.setup();
    revealEnv.mockResolvedValue("line-one\nline-two pass109\n");
    renderEditor();
    await screen.findAllByText("••••••••••••");

    const alpha = screen.getByText("ALPHA").closest("div");
    await user.click(within(alpha!).getByRole("button", { name: /^Reveal / }));
    const revealed = await screen.findByText(/line-two pass109/);

    // The element must PRESERVE the newlines rather than collapse them.
    expect(revealed.textContent).toBe("line-one\nline-two pass109\n");
    expect(revealed.className).toContain("whitespace-pre-wrap");
    // And a 40-line PEM must scroll inside its row, not push the page.
    expect(revealed.className).toContain("overflow-auto");
  });

  it("keeps edits local and Cancel restores the server snapshot", async () => {
    const user = userEvent.setup();
    renderEditor();
    await user.click(await editVars());
    const valueInputs = screen.getAllByRole("textbox", { name: /Value for / });
    await replaceSavedValue(user, valueInputs[0], "changed");
    expect(save).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(save).not.toHaveBeenCalled();
    expect(getEditVars()).toBeInTheDocument();
    expect(screen.queryByDisplayValue("changed")).not.toBeInTheDocument();
  });

  it("enables saving only while an opaque row has a pending rename", async () => {
    const user = userEvent.setup();
    renderEditor();
    await user.click(await editVars());
    const submit = screen.getByRole("button", { name: "Save and deploy" });
    const key = screen.getByDisplayValue("ALPHA");
    expect(submit).toBeDisabled();

    await user.type(key, "_RENAMED");
    expect(submit).toBeEnabled();
    await user.clear(key);
    await user.type(key, "ALPHA");
    expect(submit).toBeDisabled();
    // Focusing the key loaded its value once, as Render's editor does
    // (w1/207); unchanged, it is still not sent.
    expect(revealEnv).toHaveBeenCalledTimes(1);
    expect(revealEnv).toHaveBeenCalledWith("ALPHA");
    expect(save).not.toHaveBeenCalled();
  });

  it("commits one combined patch through Save and deploy", async () => {
    const user = userEvent.setup();
    renderEditor();
    await user.click(await editVars());
    const valueInputs = screen.getAllByRole("textbox", { name: /Value for / });
    await replaceSavedValue(user, valueInputs[0], "replacement");
    await user.click(screen.getByRole("button", { name: "Save and deploy" }));

    await waitFor(() =>
      expect(save).toHaveBeenCalledWith(
        "web",
        {
          envVars: [{ key: "ALPHA", value: "replacement" }],
          secretFiles: [],
        },
        "deploy",
      ),
    );
    expect(save).toHaveBeenCalledTimes(1);
    expect(trigger).not.toHaveBeenCalled();
  });

  // w4/m234: on a suspended service Save and deploy claimed a deployment and
  // filed one the reconciler canceled. w1/m700: Render offers a suspended
  // service no choices, so one plain Save that saves only, with no menu.
  it.each([
    ["a repository-built service", REPO_SERVICE],
    ["an image-backed service", IMAGE_SERVICE],
  ])(
    "gives a suspended %s one plain Save that deploys nothing",
    async (_kind, service) => {
      const user = userEvent.setup();
      renderEditor({ service: { ...service, suspended: true } });
      await user.click(await editVars());
      const valueInputs = screen.getAllByRole("textbox", {
        name: /Value for /,
      });
      await replaceSavedValue(user, valueInputs[0], "replacement");
      expect(
        screen.queryByRole("button", { name: "Environment save options" }),
      ).toBeNull();
      expect(
        screen.queryByRole("button", { name: /deploy|Save only/ }),
      ).toBeNull();
      await user.click(screen.getByRole("button", { name: "Save" }));
      await waitFor(() =>
        expect(save).toHaveBeenCalledWith(
          "web",
          {
            envVars: [{ key: "ALPHA", value: "replacement" }],
            secretFiles: [],
          },
          "save_only",
        ),
      );
    },
  );

  // Until the service's own read is in, nothing says what it deploys, so the
  // editor offers the one Save that deploys nothing.
  it("offers one plain Save before the service is known", async () => {
    const user = userEvent.setup();
    renderEditor({ service: null });
    await user.click(await editVars());
    await replaceSavedValue(
      user,
      screen.getAllByRole("textbox", { name: /Value for / })[0],
      "replacement",
    );
    expect(
      screen.queryByRole("button", { name: "Environment save options" }),
    ).toBeNull();
    await user.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(save.mock.calls[0][2]).toBe("save_only"));
  });

  // w4/216: a deploying save that changed nothing returns rolledOut: false
  // and starts no release. Render's toast (`Rce`) follows the choice once the
  // save stood, whatever the server started, so it reads "Triggering a
  // deploy." either way (w4/805), and nothing more is triggered.
  it.each([false, true])(
    "Save and deploy with rolledOut %s reads Render's toast for the choice",
    async (rolledOut) => {
      save.mockResolvedValue({
        envVarKeys: [],
        secretFileNames: [],
        rolledOut,
      });
      const user = userEvent.setup();
      renderEditor();
      await user.click(await editVars());
      await replaceSavedValue(
        user,
        screen.getAllByRole("textbox", { name: /Value for / })[0],
        "same",
      );
      await user.click(screen.getByRole("button", { name: "Save and deploy" }));
      await waitFor(() =>
        expect(toastSuccess).toHaveBeenCalledWith(
          "Updated environment variables for this web service.",
          { description: "Triggering a deploy." },
        ),
      );
      expect(trigger).not.toHaveBeenCalled();
    },
  );

  it("says what Save only updated, as Render does, without starting a deploy", async () => {
    const user = userEvent.setup();
    renderEditor();
    await user.click(await editVars());
    await replaceSavedValue(
      user,
      screen.getByRole("textbox", { name: "Value for ALPHA" }),
      "saved-v2",
    );
    await user.click(
      screen.getByRole("button", { name: "Environment save options" }),
    );
    await user.click(
      await screen.findByRole("menuitem", { name: "Save only" }),
    );

    await waitFor(() =>
      expect(toastSuccess).toHaveBeenCalledWith(
        "Updated environment variables for this web service.",
        { description: undefined },
      ),
    );
    expect(save).toHaveBeenCalledWith(
      "web",
      {
        envVars: [{ key: "ALPHA", value: "saved-v2" }],
        secretFiles: [],
      },
      "save_only",
    );
    expect(trigger).not.toHaveBeenCalled();
    expect(getEditVars()).toBeInTheDocument();
    // Only the operator's status can assert a saved/runtime difference: a
    // masked replacement could also be a no-op or a revert to the live value.
    expect(
      screen.queryByText(/Saved changes aren't live yet/),
    ).not.toBeInTheDocument();
  });

  it("closes an accepted draft when refresh fails and explains how to recover", async () => {
    save.mockResolvedValueOnce({ refreshFailed: true });
    const user = userEvent.setup();
    renderEditor();
    await user.click(await editVars());
    await replaceSavedValue(
      user,
      screen.getByRole("textbox", { name: "Value for ALPHA" }),
      "saved-v2",
    );
    await user.click(
      screen.getByRole("button", { name: "Environment save options" }),
    );
    await user.click(
      await screen.findByRole("menuitem", { name: "Save only" }),
    );

    await waitFor(() =>
      expect(toastWarning).toHaveBeenCalledWith(
        "Environment saved, but this page couldn't refresh. Reload to check the latest values and deployment status.",
      ),
    );
    expect(getEditVars()).toBeInTheDocument();
    expect(screen.queryByDisplayValue("saved-v2")).not.toBeInTheDocument();
    expect(toastError).not.toHaveBeenCalled();
    expect(toastSuccess).not.toHaveBeenCalled();
    expect(save).toHaveBeenCalledOnce();
    expect(trigger).not.toHaveBeenCalled();
  });

  it("keeps an uncommitted draft on write failure and gives no saved feedback", async () => {
    save.mockRejectedValueOnce(new Error("write unavailable"));
    const user = userEvent.setup();
    renderEditor();
    await user.click(await editVars());
    await replaceSavedValue(
      user,
      screen.getByRole("textbox", { name: "Value for ALPHA" }),
      "unsaved-v2",
    );
    await user.click(
      screen.getByRole("button", { name: "Environment save options" }),
    );
    await user.click(
      await screen.findByRole("menuitem", { name: "Save only" }),
    );

    await waitFor(() => expect(toastError).toHaveBeenCalled());
    expect(screen.getByDisplayValue("unsaved-v2")).toBeInTheDocument();
    expect(toastSuccess).not.toHaveBeenCalled();
    expect(toastWarning).not.toHaveBeenCalled();
    expect(trigger).not.toHaveBeenCalled();
  });

  // w4/543: a new blank row has not been gotten wrong yet, so its key rule is
  // neutral help, with no alert, until the key is typed in or left; Save
  // still waits. Two blank rows are not announced as duplicates either.
  it("shows the key rule as neutral help until the field is touched", async () => {
    const user = userEvent.setup();
    renderEditor();
    await user.click(await editVars());
    for (let i = 0; i < 2; i++) {
      await user.click(screen.getByRole("button", { name: "Add variable" }));
    }
    const keys = screen.getAllByRole("textbox", { name: "Key" });
    const key = keys[keys.length - 1];
    const rule =
      "Environment variable keys must consist of alphabetic characters, digits, '_', '-', or '.', and must not start with a digit.";
    expect(screen.getAllByText(rule).length).toBeGreaterThan(0);
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(key).toHaveAttribute("aria-invalid", "false");
    expect(
      screen.getByRole("button", { name: "Save and deploy" }),
    ).toBeDisabled();

    // Left blank, it is wrong — and blank, not a duplicate of the other:
    // Render's "Required" (w4/771).
    await user.click(key);
    await user.tab();
    expect(await screen.findByRole("alert")).toHaveTextContent(/^Required$/);
    expect(key).toHaveAttribute("aria-invalid", "true");
    expect(key).toHaveAccessibleDescription("Required");

    await user.type(key, "bad key");
    expect(await screen.findByRole("alert")).toHaveTextContent(rule);
    expect(key).toHaveAccessibleDescription(rule);
  });

  // w4/543: a saved variable's key was never pristine — clearing it says so
  // at once, so the disabled Save always has its reason in view. A key of
  // only spaces is blank too (w4/771).
  it("flags a cleared saved key at once", async () => {
    const user = userEvent.setup();
    renderEditor();
    await user.click(await editVars());
    const [saved] = screen.getAllByRole("textbox", { name: "Key" });
    await user.clear(saved);
    expect(await screen.findByRole("alert")).toHaveTextContent(/^Required$/);
    expect(saved).toHaveAttribute("aria-invalid", "true");
    await user.type(saved, "  ");
    expect(screen.getByRole("alert")).toHaveTextContent(/^Required$/);
  });

  // w5/m149: Render lets a service set PORT, so the editor saves it like any
  // other key.
  it("saves a PORT variable like any other key", async () => {
    const user = userEvent.setup();
    renderEditor();
    await user.click(await editVars());
    await user.click(screen.getByRole("button", { name: "Add variable" }));
    const keys = screen.getAllByRole("textbox", { name: "Key" });
    await user.type(keys[keys.length - 1], "PORT");
    await user.type(
      screen.getByRole("textbox", { name: "Value for PORT" }),
      "8080",
    );

    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Save and deploy" }));
    await waitFor(() =>
      expect(save).toHaveBeenCalledWith(
        "web",
        {
          envVars: [{ key: "PORT", value: "8080" }],
          secretFiles: [],
        },
        "deploy",
      ),
    );
  });

  // w21/047: the server's value rules mark the value's row before Save, instead
  // of a toast after the round trip with the draft kept and the row unmarked.
  it.each([
    ["PORT=abc", "PORT", "abc", /PORT must be a whole number from 1 to 65535/],
    ["PORT=18012", "PORT", "18012", /not 18012, 18013 or 19099/],
    [
      "a 140000-character value",
      "QA_BIG",
      "x".repeat(140000),
      /at most 131,071 bytes/,
    ],
  ])(
    "marks %s in its row and holds Save",
    async (_label, name, value, message) => {
      const user = userEvent.setup();
      renderEditor();
      await user.click(await editVars());
      await user.click(screen.getByRole("button", { name: "Add variable" }));
      const keys = screen.getAllByRole("textbox", { name: "Key" });
      await user.type(keys[keys.length - 1], name);
      const field = screen.getByRole("textbox", { name: `Value for ${name}` });
      await user.click(field);
      await user.paste(value);

      expect(field).toHaveAttribute("aria-invalid", "true");
      expect(field).toHaveAccessibleDescription(message);
      // The mark is on the value, not the key.
      expect(keys[keys.length - 1]).not.toHaveAttribute("aria-invalid", "true");
      expect(
        screen.getByRole("button", { name: "Save and deploy" }),
      ).toBeDisabled();
      expect(save).not.toHaveBeenCalled();
    },
  );

  // w2/m95 t002: the value field used to be a single-line <input>, which the
  // browser flattens a pasted line break out of before React ever sees it — a
  // pasted PEM key was saved changed, silently.
  it("keeps the line breaks of a pasted multi-line value all the way to the patch", async () => {
    const user = userEvent.setup();
    renderEditor();
    await user.click(await editVars());
    const value = screen.getAllByRole("textbox", { name: /Value for / })[0];
    await loadSavedValue(user, value);
    await user.clear(value);
    await user.paste("first\nsecond\nthird");

    expect((value as HTMLTextAreaElement).value).toBe("first\nsecond\nthird");

    await user.click(screen.getByRole("button", { name: "Save and deploy" }));
    await waitFor(() =>
      expect(save).toHaveBeenCalledWith(
        "web",
        {
          envVars: [{ key: "ALPHA", value: "first\nsecond\nthird" }],
          secretFiles: [],
        },
        "deploy",
      ),
    );
  });

  // The other half of w1/099: an imported multi-line draft rendered run
  // together even though state held the newlines, because an <input> cannot
  // display them.
  it("displays an imported multi-line draft on its own lines", async () => {
    const user = userEvent.setup();
    renderEditor();
    await user.click(await editVars());
    await user.click(
      screen.getByRole("button", { name: "More ways to add a variable" }),
    );
    await user.click(
      await screen.findByRole("menuitem", { name: "Import from .env" }),
    );
    await user.click(screen.getByRole("textbox", { name: "Dotenv contents" }));
    await user.paste(
      'PEM="-----BEGIN KEY-----\\nline-one\\nline-two\\n-----END KEY-----"',
    );
    await user.click(screen.getByRole("button", { name: "Add variables" }));

    const imported = screen.getByRole("textbox", { name: "Value for PEM" });
    expect(imported.tagName).toBe("TEXTAREA");
    expect((imported as HTMLTextAreaElement).value).toBe(
      "-----BEGIN KEY-----\nline-one\nline-two\n-----END KEY-----",
    );
  });

  it("stages dotenv import, generated secrets, and file upload without writing", async () => {
    const user = userEvent.setup();
    const { container } = renderEditor();
    await user.click(await editVars());
    await user.click(await editFiles());

    await user.click(
      screen.getByRole("button", { name: "More ways to add a variable" }),
    );
    await user.click(
      await screen.findByRole("menuitem", { name: "Import from .env" }),
    );
    await user.type(
      screen.getByRole("textbox", { name: "Dotenv contents" }),
      "IMPORTED=from-file",
    );
    await user.click(screen.getByRole("button", { name: "Add variables" }));
    expect(screen.getByDisplayValue("IMPORTED")).toBeInTheDocument();
    expect(screen.getByDisplayValue("from-file")).toBeInTheDocument();

    await user.click(
      screen.getByRole("button", { name: "More ways to add a variable" }),
    );
    await user.click(
      await screen.findByRole("menuitem", { name: "Generated secret" }),
    );
    const generatedRow =
      screen.getByDisplayValue("NEW_SECRET").parentElement?.parentElement;
    expect(
      (
        within(generatedRow!).getByRole("textbox", {
          name: "Value for NEW_SECRET",
        }) as HTMLInputElement
      ).value,
    ).toMatch(/^[0-9a-f]{32}$/);

    const upload = container.querySelector<HTMLInputElement>(
      'input[type="file"][multiple]',
    );
    expect(upload).not.toBeNull();
    // w4/497: the native input is not a second focusable control.
    expect(upload).not.toBeVisible();
    const certificate = new File(["certificate"], "cert.pem", {
      type: "text/plain",
    });
    Object.defineProperty(certificate, "arrayBuffer", {
      value: vi
        .fn()
        .mockResolvedValue(new TextEncoder().encode("certificate").buffer),
    });
    await user.upload(upload!, certificate);
    expect(await screen.findByDisplayValue("cert.pem")).toBeInTheDocument();
    expect(save).not.toHaveBeenCalled();

    // A binary file is added as Render's readAsText reads it, each invalid
    // byte replaced by U+FFFD (w4/808; w8-routine/029 refused it).
    const keystore = new File(["binary"], "keystore.p12", {
      type: "application/x-pkcs12",
    });
    Object.defineProperty(keystore, "arrayBuffer", {
      value: vi
        .fn()
        .mockResolvedValue(new Uint8Array([0x30, 0x82, 0xff, 0xfe]).buffer),
    });
    await user.upload(upload!, keystore);
    expect(await screen.findByDisplayValue("keystore.p12")).toBeInTheDocument();
    expect(save).not.toHaveBeenCalled();
  });

  // w4/347: "Save, rebuild, and deploy" used to save with save_only and then
  // open a Manual Deploy from the client, so the rebuild read as Manual Deploy.
  // One rebuild save now does both, recorded as a configuration change.
  async function rebuildSave(user: ReturnType<typeof userEvent.setup>) {
    await user.click(await editVars());
    await replaceSavedValue(
      user,
      screen.getAllByRole("textbox", { name: /Value for / })[0],
      "replacement",
    );
    await user.click(
      screen.getByRole("button", { name: "Environment save options" }),
    );
    await user.click(
      await screen.findByRole("menuitem", {
        name: "Save, rebuild, and deploy",
      }),
    );
  }

  it("rebuilds in the one save call, never through a Manual Deploy", async () => {
    save.mockResolvedValueOnce({
      envVarKeys: [],
      secretFileNames: [],
      rolledOut: true,
    });
    const user = userEvent.setup();
    renderEditor({ service: REPO_SERVICE });
    await rebuildSave(user);

    await waitFor(() => expect(save).toHaveBeenCalledTimes(1));
    expect(save.mock.calls[0][2]).toBe("rebuild");
    expect(trigger).not.toHaveBeenCalled();
    expect(toastSuccess).toHaveBeenCalledWith(
      "Updated environment variables for this web service.",
      { description: "Triggering a deploy." },
    );
    expect(
      screen.queryByText("Configuration saved; rollout incomplete"),
    ).not.toBeInTheDocument();
  });

  // w4/793: Render's save whose deploy was refused re-reads the variables,
  // leaves Edit, and warns until dismissed: "Updated environment variables
  // for this web service. We weren't able to trigger a deploy. <reason>". It
  // offers no retry, so bex's retry banner is gone from a service's save.
  it.each([
    [
      "the server's reason",
      "billing is suspended for this workspace",
      "We weren't able to trigger a deploy. Billing is suspended for this workspace",
    ],
    [
      "no reason when the server gives none",
      null,
      "We weren't able to trigger a deploy.",
    ],
  ])(
    "keeps a saved rebuild whose rollout did not start and warns with %s",
    async (_case, rolloutError, description) => {
      save.mockResolvedValueOnce({
        envVarKeys: [],
        secretFileNames: [],
        rolledOut: false,
        rolloutError,
      });
      const user = userEvent.setup();
      renderEditor({ service: REPO_SERVICE });
      await rebuildSave(user);

      await waitFor(() =>
        expect(toastWarning).toHaveBeenCalledWith(
          "Updated environment variables for this web service.",
          { description, duration: Infinity, closeButton: true },
        ),
      );
      expect(toastSuccess).not.toHaveBeenCalled();
      expect(toastError).not.toHaveBeenCalled();
      // The save stood: the editor is back in its read view, with no retry.
      expect(await editVars()).toBeEnabled();
      expect(
        screen.queryByText("Configuration saved; rollout incomplete"),
      ).not.toBeInTheDocument();
      expect(
        screen.queryByRole("button", { name: "Retry rollout" }),
      ).not.toBeInTheDocument();
      expect(save).toHaveBeenCalledOnce();
      expect(trigger).not.toHaveBeenCalled();
    },
  );

  it("disables Edit with a role reason for a contributor without can_create", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "CONTRIBUTOR", canCreate: false }),
    );
    renderEditor();
    expect(await editVars()).toBeDisabled();
    expect(await editFiles()).toBeDisabled();
    // Reveal stays can_view_sensitive — a contributor who can view still reveals.
    expect(
      screen.getAllByRole("button", { name: /^Reveal / })[0],
    ).toBeEnabled();
  });

  it("lets an admin enter the write draft", async () => {
    const user = userEvent.setup();
    renderEditor();
    const edit = await editVars();
    expect(edit).toBeEnabled();
    await user.click(edit);
    expect(screen.getByRole("button", { name: "Add variable" })).toBeEnabled();
    expect(
      screen.getByRole("button", { name: "Delete ALPHA" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Delete BETA" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("textbox", { name: "Value for ALPHA" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("textbox", { name: "Value for BETA" }),
    ).toBeInTheDocument();
    // Key textboxes keep the generic column name (their value is the identity).
    expect(screen.getAllByRole("textbox", { name: "Key" })).toHaveLength(2);
  });

  it("keeps generic names on a still-empty new env row (m101/t013)", async () => {
    const user = userEvent.setup();
    renderEditor();
    await user.click(await editVars());
    await user.click(screen.getByRole("button", { name: "Add variable" }));
    expect(
      screen.getByRole("textbox", { name: /^Value$/ }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: /^Delete$/ }),
    ).toBeInTheDocument();
  });

  it("names the per-row copy button and toast after the one value copied (w6/044)", async () => {
    const user = userEvent.setup();
    renderEditor();

    // The bulk "Copy env vars" label belongs to the Export menu only — no
    // per-row button may borrow it.
    const copyAlpha = await screen.findByRole("button", { name: "Copy ALPHA" });
    expect(
      screen.queryByRole("button", { name: "Copy env vars" }),
    ).not.toBeInTheDocument();

    await user.click(copyAlpha);
    await waitFor(() =>
      expect(toastSuccess).toHaveBeenCalledWith("ALPHA copied"),
    );
    expect(revealEnv).toHaveBeenCalledWith("ALPHA");

    // The secret-file row is not an env var at all — its copy is named and
    // toasted by file name too.
    await user.click(screen.getByRole("button", { name: "Copy token.txt" }));
    await waitFor(() =>
      expect(toastSuccess).toHaveBeenCalledWith("token.txt copied"),
    );
    expect(revealFile).toHaveBeenCalledWith("token.txt");
    expect(toastSuccess).not.toHaveBeenCalledWith("Environment copied");
  });

  it("starts an empty Secret Files card directly in edit mode and stages a blank row on Add secret file (w6/057, w35/006)", async () => {
    fileNames = [];
    const user = userEvent.setup();
    renderEditor();

    const files = await filesCard();
    expect(within(files).getByText("No secret files")).toBeInTheDocument();
    expect(within(files).queryByRole("button", { name: "Edit" })).toBeNull();
    // No Save/Cancel footer until a row is staged.
    expect(within(files).queryByRole("button", { name: "Cancel" })).toBeNull();
    expect(
      within(files).getByRole("button", { name: "Upload files" }),
    ).toBeEnabled();
    await user.click(
      within(files).getByRole("button", { name: "Add secret file" }),
    );

    // A blank file row is staged and the card's save footer appears.
    expect(
      within(files).getByRole("textbox", { name: "File name" }),
    ).toHaveValue("");
    expect(
      within(files).getByRole("button", { name: "Save and deploy" }),
    ).toBeInTheDocument();
    expect(save).not.toHaveBeenCalled();
  });

  it("shows the file-name rule as neutral help until the field is touched (w6/057)", async () => {
    fileNames = [];
    const user = userEvent.setup();
    renderEditor();
    await user.click(
      await screen.findByRole("button", { name: "Add secret file" }),
    );

    const nameInput = screen.getByRole("textbox", { name: "File name" });
    const rule =
      "File names must consist of alphabetic characters, digits, '_', '-', or '.', and must start with a letter or '.'.";
    // Pristine: the rule is visible but neutral — no alert, no aria-invalid.
    expect(screen.getByText(rule)).toBeInTheDocument();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(nameInput).toHaveAttribute("aria-invalid", "false");

    // Typing an invalid name upgrades the same rule to error styling.
    await user.type(nameInput, "bad/name");
    expect(await screen.findByRole("alert")).toHaveTextContent(rule);
    expect(nameInput).toHaveAttribute("aria-invalid", "true");
    expect(nameInput).toHaveAccessibleDescription(rule);
  });
  // w4/m741: a variable the service's render.yaml declares can be changed
  // outside the Blueprint, as on Render, until the next sync writes the file's
  // value back. The row edits like any other and says so, in read mode and in
  // the draft, before anyone reveals its value (w4/m120 put the flag on the key
  // list for that).
  it("edits a Blueprint-declared variable like any other and notes the next sync restores it", async () => {
    envKeys = [
      { id: "MESSAGE", key: "MESSAGE", managedBy: "blueprint" },
      { id: "BETA", key: "BETA", managedBy: "" },
    ];
    const user = userEvent.setup();
    renderEditor();

    // Read mode: the note is on the declared row only.
    const note = /next Blueprint sync sets it back to the file's value/;
    expect(await screen.findByText("Managed by blueprint")).toBeInTheDocument();
    expect(screen.getAllByText(note)).toHaveLength(1);
    expect(screen.getByRole("button", { name: "Copy MESSAGE" })).toBeEnabled();

    await user.click(getEditVars());

    // Draft mode: the declared row has its key, value and delete, and its note.
    expect(screen.getByDisplayValue("MESSAGE")).toBeEnabled();
    expect(screen.getByDisplayValue("BETA")).toBeEnabled();
    expect(
      screen.getByRole("button", { name: "Delete MESSAGE" }),
    ).toBeEnabled();
    expect(screen.getAllByText("Managed by blueprint")).toHaveLength(1);
    expect(screen.getAllByText(note)).toHaveLength(1);

    await replaceSavedValue(
      user,
      screen.getByRole("textbox", { name: "Value for MESSAGE" }),
      "changed",
    );
    await user.click(screen.getByRole("button", { name: "Delete BETA" }));
    await user.click(screen.getByRole("button", { name: "Save and deploy" }));

    await waitFor(() => expect(save).toHaveBeenCalledTimes(1));
    expect(save.mock.calls[0][1]).toEqual({
      envVars: [
        { key: "BETA", delete: true },
        { key: "MESSAGE", value: "changed" },
      ],
      secretFiles: [],
    });
  });

  it("deletes a Blueprint-declared variable and replaces one with an imported row", async () => {
    envKeys = [
      { id: "MESSAGE", key: "MESSAGE", managedBy: "blueprint" },
      { id: "KEEPME", key: "KEEPME", managedBy: "blueprint" },
    ];
    const user = userEvent.setup();
    renderEditor();
    await user.click(await editVars());

    await user.click(screen.getByRole("button", { name: "Delete KEEPME" }));
    await user.click(
      screen.getByRole("button", { name: "More ways to add a variable" }),
    );
    await user.click(
      await screen.findByRole("menuitem", { name: "Import from .env" }),
    );
    await user.type(
      screen.getByRole("textbox", { name: "Dotenv contents" }),
      "MESSAGE=imported",
    );
    await user.click(screen.getByRole("button", { name: "Add variables" }));
    expect(screen.getByDisplayValue("imported")).toBeInTheDocument();
    // The import adds a row beside the declared one (w4/772); deleting the
    // declared one leaves the import's.
    await user.click(
      screen.getAllByRole("button", { name: "Delete MESSAGE" })[0],
    );
    await user.click(screen.getByRole("button", { name: "Save and deploy" }));

    await waitFor(() => expect(save).toHaveBeenCalledTimes(1));
    expect(save.mock.calls[0][1]).toEqual({
      envVars: [
        { key: "KEEPME", delete: true },
        { key: "MESSAGE", value: "imported" },
      ],
      secretFiles: [],
    });
  });

  it("shows no note on a row whose flag has not arrived, and keeps it editable", async () => {
    // Old cached data mid-refetch: the field is absent, not empty.
    envKeys = [{ id: "ALPHA", key: "ALPHA" }];
    envKeysLoading = true;
    const user = userEvent.setup();
    renderEditor();

    await user.click(await editVars());
    expect(
      screen.getByRole("textbox", { name: "Value for ALPHA" }),
    ).toBeEnabled();
    expect(screen.queryByText("Managed by blueprint")).not.toBeInTheDocument();
  });
});

// w4/139: restoring a stranded draft reinstated its stored row ids while this
// mount's allocator restarted at 0, so the next added row could be handed an id
// a restored row already held. `updateRow` acts on EVERY row whose id matches,
// so one key edit rewrote two rows, one value edit rewrote two, and one delete
// removed two — live, the stored draft showed ids ["new-env:0", "new-env:0"].
// Restoration is exercised for real here (a genuine unmount/remount over
// sessionStorage), because mocking it away is exactly what left this untested.
// w8/253: a Docker build also gets each secret file in the root of its build
// context, as on Render, where `COPY . .` then bakes it into the image. The
// file dialog says so for a Docker service and names .dockerignore.
describe("ServiceEnvironmentEditor secret file dialog for a Docker build (w8/253)", () => {
  async function openNewFileDialog(dockerBuild: boolean) {
    fileNames = [];
    const user = userEvent.setup();
    renderEditor({ dockerBuild });
    await user.click(
      await screen.findByRole("button", { name: "Add secret file" }),
    );
    await user.click(
      (await screen.findAllByRole("button", { name: /contents/i })).at(-1)!,
    );
    return screen.findByRole("dialog");
  }

  it("names the build context and .dockerignore for a Docker service", async () => {
    const dialog = await openNewFileDialog(true);
    expect(dialog).toHaveTextContent(
      "This file is mounted read-only at /etc/secrets after the next deploy. A Docker build also finds it in the root of its build context: list it in .dockerignore to keep it out of your image.",
    );
  });

  it("keeps the /etc/secrets sentence alone for any other service", async () => {
    const dialog = await openNewFileDialog(false);
    expect(dialog).toHaveTextContent(
      "This file is mounted read-only at /etc/secrets after the next deploy.",
    );
    expect(dialog).not.toHaveTextContent("build context");
  });
});

// Render's Secret Files card tells where the files are, by kind of service
// (index-cUtRrPdm.js, read 2026-12-01): bex's card said only /etc/secrets,
// after the next deploy (w4/m738).
describe("ServiceEnvironmentEditor Secret Files card copy (w4/m738)", () => {
  const lead =
    "Store plaintext files containing secret data (such as a .env file or a private key).";
  const where = "from your app's root, or from /etc/secrets/<filename>.";
  it.each([
    [undefined, "during builds and at runtime"],
    ["default", "during builds and at runtime"],
    ["build-time-only", "during builds"],
    ["run-time-only", "at runtime"],
  ] as const)("%s says Access %s", async (access, when) => {
    renderEditor({ secretFilesAccess: access });
    const card = (
      await screen.findByRole("heading", { name: "Secret Files" })
    ).closest("[data-slot=card]") as HTMLElement;
    expect(card).toHaveTextContent(`${lead} Access ${when} ${where}`);
  });
});

describe("ServiceEnvironmentEditor restored-draft row identity (w4/139)", () => {
  beforeEach(() => {
    sessionStorage.clear();
    envKeys = [];
    fileNames = [];
  });

  async function addVariable(user: ReturnType<typeof userEvent.setup>) {
    await user.click(screen.getByRole("button", { name: "Add variable" }));
  }

  it("keeps a restored variable independent of one added afterwards", async () => {
    const user = userEvent.setup();
    const first = renderEditor();

    await screen.findByRole("button", { name: "Add variable" });
    await addVariable(user);
    await user.type(screen.getByRole("textbox", { name: "Key" }), "QA_FIRST");
    await user.type(
      screen.getByRole("textbox", { name: "Value for QA_FIRST" }),
      "qa-first-draft",
    );

    // The reload: this mount goes away, the draft survives in sessionStorage.
    first.unmount();
    renderEditor();
    expect(await screen.findByText("Restored unsaved changes")).toBeVisible();
    // No sign-in happened, so the notice names none (w4/337).
    expect(
      screen.getByText(
        "Your unsaved environment edits were restored. Review them, then save or discard.",
      ),
    ).toBeVisible();

    await addVariable(user);
    const keys = screen.getAllByRole("textbox", { name: "Key" });
    expect(keys).toHaveLength(2);
    await user.type(keys[1]!, "QA_SECOND");

    // The live symptom was BOTH keys becoming QA_SECOND.
    expect(keys[0]).toHaveValue("QA_FIRST");
    expect(keys[1]).toHaveValue("QA_SECOND");

    await user.type(
      screen.getByRole("textbox", { name: "Value for QA_SECOND" }),
      "qa-second-draft",
    );
    expect(
      screen.getByRole("textbox", { name: "Value for QA_FIRST" }),
    ).toHaveValue("qa-first-draft");

    // …and the duplicate-key validation that followed from it.
    expect(screen.queryByText(/Duplicate key/)).not.toBeInTheDocument();
  });

  it("deletes only the row the user asked to delete", async () => {
    const user = userEvent.setup();
    const first = renderEditor();

    await screen.findByRole("button", { name: "Add variable" });
    await addVariable(user);
    await user.type(screen.getByRole("textbox", { name: "Key" }), "QA_FIRST");

    first.unmount();
    renderEditor();
    expect(await screen.findByText("Restored unsaved changes")).toBeVisible();

    await addVariable(user);
    const keys = screen.getAllByRole("textbox", { name: "Key" });
    await user.type(keys[1]!, "QA_SECOND");

    await user.click(screen.getByRole("button", { name: "Delete QA_SECOND" }));

    // Live, this removed both rows and left zero key inputs.
    const remaining = screen.getAllByRole("textbox", { name: "Key" });
    expect(remaining).toHaveLength(1);
    expect(remaining[0]).toHaveValue("QA_FIRST");
  });

  it("keeps a restored secret file independent of one added afterwards", async () => {
    const user = userEvent.setup();
    const first = renderEditor();

    await user.click(
      await screen.findByRole("button", { name: "Add secret file" }),
    );
    await user.type(
      screen.getByRole("textbox", { name: "File name" }),
      "qa-first.txt",
    );

    first.unmount();
    renderEditor();
    expect(await screen.findByText("Restored unsaved changes")).toBeVisible();
    // Only the Secret Files draft was restored; the empty Variables card stays
    // in its clean 0-row edit mode with no restored rows.
    const vars = await varsCard();
    expect(
      within(vars).getByRole("button", { name: "Add variable" }),
    ).toBeEnabled();
    expect(within(vars).queryByRole("textbox", { name: "Key" })).toBeNull();

    await user.click(screen.getByRole("button", { name: "Add secret file" }));
    const names = screen.getAllByRole("textbox", { name: "File name" });
    expect(names).toHaveLength(2);
    await user.type(names[1]!, "qa-second.txt");

    expect(names[0]).toHaveValue("qa-first.txt");
    expect(names[1]).toHaveValue("qa-second.txt");
  });

  it("carries every non-id field of a restored draft through untouched", async () => {
    // A server-backed row (existing key), an edited value, and a deletion all
    // have to survive re-keying — the ids are local, everything else is state.
    envKeys = [{ id: "ALPHA", key: "ALPHA", managedBy: "" }];
    const user = userEvent.setup();
    const first = renderEditor();

    await user.click(await editVars());
    await addVariable(user);
    const keys = screen.getAllByRole("textbox", { name: "Key" });
    await user.type(keys[keys.length - 1]!, "QA_NEW");
    await user.type(
      screen.getByRole("textbox", { name: "Value for QA_NEW" }),
      "qa-new-draft",
    );

    first.unmount();
    renderEditor();
    expect(await screen.findByText("Restored unsaved changes")).toBeVisible();

    // The persisted row is still recognised as persisted (not re-created), and
    // the new row still carries its typed value.
    const restoredKeys = screen.getAllByRole("textbox", { name: "Key" });
    expect(
      restoredKeys.map((input) => (input as HTMLInputElement).value),
    ).toContain("QA_NEW");
    expect(
      screen.getByRole("textbox", { name: "Value for QA_NEW" }),
    ).toHaveValue("qa-new-draft");
    expect(
      screen.getByRole("textbox", { name: "Value for ALPHA" }),
    ).toBeInTheDocument();
  });
});

// w4/260: a background capability refresh passes through "checking", which
// gives each action a reason tooltip for a moment. PermissionTooltip then moves
// its child in the tree; a DropdownMenu root inside it remounted and dropped
// the open menu. The root now stays put — the open menu survives, refuses to
// act while checking, and recovers without replaying anything.
describe("ServiceEnvironmentEditor across a capability refresh (w4/260)", () => {
  let current = mockCapabilities();
  const listeners = new Set<() => void>();
  function subscribe(listener: () => void) {
    listeners.add(listener);
    return () => listeners.delete(listener);
  }
  function setCapabilities(next: ReturnType<typeof mockCapabilities>) {
    current = next;
    act(() => listeners.forEach((listener) => listener()));
  }
  const checking = () =>
    mockCapabilities({
      role: null,
      canCreate: false,
      canViewSensitive: false,
      loading: true,
      loaded: false,
      stale: true,
    });

  beforeEach(() => {
    current = mockCapabilities();
    listeners.clear();
    vi.mocked(useCapabilities).mockImplementation(() =>
      useSyncExternalStore(subscribe, () => current),
    );
  });

  async function expectSurvivesChecking(itemName: string) {
    const menu = await screen.findByRole("menu");
    setCapabilities(checking());
    expect(screen.getByRole("menu")).toBe(menu);
    const item = screen.getByRole("menuitem", { name: itemName });
    expect(item).toHaveAttribute("aria-disabled", "true");
    await userEvent.setup().click(item);
    expect(screen.getByRole("menu")).toBe(menu);
    setCapabilities(mockCapabilities());
    expect(screen.getByRole("menu")).toBe(menu);
    expect(
      screen.getByRole("menuitem", { name: itemName }),
    ).not.toHaveAttribute("aria-disabled");
  }

  it("keeps Export open and inert while checking, then copies on request", async () => {
    const user = userEvent.setup();
    renderEditor();
    await user.click(await screen.findByRole("button", { name: "Export" }));
    await expectSurvivesChecking("Copy env vars");
    expect(revealEnv).not.toHaveBeenCalled();

    await user.click(screen.getByRole("menuitem", { name: "Copy env vars" }));
    await waitFor(() =>
      expect(toastSuccess).toHaveBeenCalledWith("Environment copied"),
    );
    expect(revealEnv).toHaveBeenCalledTimes(2);
    expect(screen.queryByRole("menu")).toBeNull();
  });

  it("keeps Add variable open and inert while checking, then closes on Escape", async () => {
    const user = userEvent.setup();
    renderEditor();
    await user.click(await editVars());
    const rows = screen.getAllByRole("textbox", {
      name: /Value for /,
      hidden: true,
    }).length;
    await user.click(
      screen.getByRole("button", { name: "More ways to add a variable" }),
    );
    await expectSurvivesChecking("Generated secret");
    expect(
      screen.getAllByRole("textbox", { name: /Value for /, hidden: true }),
    ).toHaveLength(rows);
    expect(screen.queryByDisplayValue("NEW_SECRET")).toBeNull();

    await user.keyboard("{Escape}");
    expect(screen.queryByRole("menu")).toBeNull();
    expect(
      screen.getAllByRole("textbox", { name: /Value for /, hidden: true }),
    ).toHaveLength(rows);
  });

  it("keeps Save options open and inert while checking, then saves once on request", async () => {
    const user = userEvent.setup();
    renderEditor();
    await user.click(await editVars());
    await replaceSavedValue(
      user,
      screen.getByRole("textbox", { name: "Value for ALPHA" }),
      "v2",
    );
    await user.click(
      screen.getByRole("button", { name: "Environment save options" }),
    );
    await expectSurvivesChecking("Save only");
    expect(save).not.toHaveBeenCalled();

    await user.click(screen.getByRole("menuitem", { name: "Save only" }));
    await waitFor(() => expect(save).toHaveBeenCalledTimes(1));
    expect(save).toHaveBeenCalledWith(
      "web",
      { envVars: [{ key: "ALPHA", value: "v2" }], secretFiles: [] },
      "save_only",
    );
  });

  // w3-routine/285: a field turned off for the check loses the cursor and what
  // is typed next. Only the buttons wait for it.
  it("takes typing while checking, and holds the buttons", async () => {
    const user = userEvent.setup();
    renderEditor();
    await user.click(await editVars());
    await user.click(screen.getByRole("button", { name: "Add variable" }));
    const key = screen.getAllByRole("textbox", { name: "Key" }).at(-1)!;
    await user.type(key, "NEW");
    const field = screen.getByRole("textbox", { name: "Value for NEW" });
    await user.type(field, "half");

    setCapabilities(checking());
    expect(field).toHaveFocus();
    await user.type(field, " and the rest");
    await user.type(key, "_KEY");
    for (const name of ["Add variable", "Delete NEW_KEY", "Save and deploy"])
      expect(screen.getByRole("button", { name })).toBeDisabled();
    // A .env pasted into the key still becomes variables.
    await user.click(key);
    await user.paste("PASTED=1\nTWICE=2");

    setCapabilities(mockCapabilities());
    expect(field).toHaveValue("half and the rest");
    expect(
      screen.getByRole("textbox", { name: "Value for TWICE" }),
    ).toHaveValue("2");
  });

  it("does not let a value hidden by the check be typed over", async () => {
    const user = userEvent.setup();
    renderEditor();
    await user.click(await editVars());
    const field = screen.getByRole("textbox", { name: "Value for ALPHA" });
    await loadSavedValue(user, field);
    const saved = (field as HTMLTextAreaElement).value;
    expect(saved).not.toBe("");

    setCapabilities(checking());
    expect(field).toHaveValue("");
    expect(field).toBeEnabled();
    expect(field).toHaveFocus();
    await user.type(field, "x");

    setCapabilities(mockCapabilities());
    expect(field).toHaveValue(saved);
    expect(field).toHaveFocus();
    await user.type(field, "!");
    expect(field).toHaveValue(`${saved}!`);
  });

  it("keeps the .env import open with its text while checking", async () => {
    const user = userEvent.setup();
    renderEditor();
    await user.click(await editVars());
    await user.click(
      screen.getByRole("button", { name: "More ways to add a variable" }),
    );
    await user.click(
      await screen.findByRole("menuitem", { name: "Import from .env" }),
    );
    const text = screen.getByRole("textbox", { name: "Dotenv contents" });
    await user.type(text, "GAMMA=");

    setCapabilities(checking());
    await user.type(text, "3");
    expect(text).toBeInTheDocument();
    expect(text).toHaveValue("GAMMA=3");
    const add = screen.getByRole("button", { name: "Add variables" });
    expect(add).toBeDisabled();
    await user.type(text, "{Control>}{Enter}{/Control}");
    expect(text).toBeInTheDocument();

    setCapabilities(mockCapabilities());
    await user.click(add);
    expect(
      screen.getByRole("textbox", { name: "Value for GAMMA" }),
    ).toHaveValue("3");
  });

  it("takes a file's contents while checking, and never over ones it hides", async () => {
    const user = userEvent.setup();
    renderEditor();
    await user.click(await editFiles());
    // Loaded by the name's focus, so the row holds them before they open.
    await user.click(screen.getByRole("textbox", { name: "File name" }));
    await waitFor(() => expect(revealFile).toHaveBeenCalledOnce());
    await user.click(
      screen.getByRole("button", { name: "View contents of token.txt" }),
    );
    const contents = () =>
      within(screen.getByRole("dialog")).getByRole("textbox");
    const saved = (contents() as HTMLTextAreaElement).value;
    expect(saved).not.toBe("");

    setCapabilities(checking());
    expect(contents()).toHaveValue("");
    await user.type(contents(), "x");
    setCapabilities(mockCapabilities());
    expect(contents()).toHaveValue(saved);

    await user.type(contents(), " more");
    setCapabilities(checking());
    await user.type(contents(), " text");
    expect(contents()).toHaveValue(`${saved} more text`);
    expect(screen.getByRole("button", { name: "Done" })).toBeDisabled();
    setCapabilities(mockCapabilities());
    await user.click(screen.getByRole("button", { name: "Done" }));
    expect(
      screen.getByRole("button", { name: "Edit contents of token.txt" }),
    ).toBeEnabled();
  });
});

// w4/m205: two file selections can decode at once. Each used to judge names by
// the draft it started from, so both accepted the same name and the editor
// built a draft its own Save refuses. Reads are held open here so the tests
// choose the completion order.
describe("ServiceEnvironmentEditor overlapping file uploads (w4/m205)", () => {
  function heldFile(name: string, text: string) {
    const file = new File([text], name, { type: "text/plain" });
    let release: (bytes: ArrayBuffer) => void = () => undefined;
    const read = new Promise<ArrayBuffer>((resolve) => {
      release = resolve;
    });
    Object.defineProperty(file, "arrayBuffer", { value: () => read });
    return {
      file,
      land: () =>
        act(async () => {
          release(new TextEncoder().encode(text).buffer as ArrayBuffer);
          await read;
        }),
    };
  }
  function select(container: HTMLElement, ...files: File[]) {
    const input = container.querySelector<HTMLInputElement>(
      'input[type="file"][multiple]',
    )!;
    fireEvent.change(input, { target: { files } });
  }
  const rows = (name: string) => screen.queryAllByDisplayValue(name);
  const saveButton = () =>
    screen.getByRole("button", { name: "Save and deploy" });
  async function edit() {
    const user = userEvent.setup();
    const view = renderEditor();
    await user.click(await editFiles());
    return { user, ...view };
  }
  async function savedFiles(user: ReturnType<typeof userEvent.setup>) {
    await user.click(saveButton());
    await waitFor(() => expect(save).toHaveBeenCalled());
    return save.mock.calls[0][1].secretFiles;
  }

  // w4/776: Render's Upload files adds a row for every file, so a name the
  // draft holds is added and marked as a repeat; w4/628 skipped it.
  it.each([
    ["first selection lands first", [0, 1]],
    ["second selection lands first", [1, 0]],
  ])(
    "adds both copies of a name selected twice while decoding and marks the later one (%s)",
    async (_label, order) => {
      const { user, container } = await edit();
      const batches = [
        [heldFile("dup.txt", "from-first"), heldFile("a.txt", "a")],
        [heldFile("dup.txt", "from-second"), heldFile("b.txt", "b")],
      ];
      select(container, ...batches[0].map((held) => held.file));
      select(container, ...batches[1].map((held) => held.file));
      for (const index of order) {
        for (const held of batches[index]) await held.land();
      }

      await waitFor(() => expect(rows("b.txt")).toHaveLength(1));
      expect(rows("a.txt")).toHaveLength(1);
      const copies = rows("dup.txt");
      expect(copies.map((row) => row.getAttribute("aria-invalid"))).toEqual([
        "false",
        "true",
      ]);
      expect(screen.getByRole("alert")).toHaveTextContent(
        'Duplicate key "dup.txt" is not allowed.',
      );
      expect(saveButton()).toBeDisabled();

      // Removing the repeat saves the copy that reached the draft first.
      await user.click(
        screen.getAllByRole("button", {
          name: "Delete secret file dup.txt",
        })[1],
      );
      expect(saveButton()).toBeEnabled();
      const kept = order[0] === 0 ? "from-first" : "from-second";
      const saved = await savedFiles(user);
      expect(saved).toEqual(
        expect.arrayContaining([
          { name: "dup.txt", content: kept },
          { name: "a.txt", content: "a" },
          { name: "b.txt", content: "b" },
        ]),
      );
      expect(
        saved.filter((file: { name: string }) => file.name === "dup.txt"),
      ).toHaveLength(1);
    },
  );

  it("keeps every distinct file from two overlapping selections", async () => {
    const { container } = await edit();
    const first = heldFile("one.txt", "1");
    const second = heldFile("two.txt", "2");
    select(container, first.file);
    select(container, second.file);
    await second.land();
    await first.land();
    await waitFor(() => expect(rows("one.txt")).toHaveLength(1));
    expect(rows("two.txt")).toHaveLength(1);
    expect(saveButton()).toBeEnabled();
  });

  it("marks a duplicate selected after the first batch settled, and one repeated inside a batch", async () => {
    const { container } = await edit();
    const first = heldFile("cert.pem", "first");
    select(container, first.file);
    await first.land();
    await waitFor(() => expect(rows("cert.pem")).toHaveLength(1));

    const again = heldFile("cert.pem", "second");
    select(container, again.file);
    await again.land();
    await waitFor(() => expect(rows("cert.pem")).toHaveLength(2));
    expect(rows("cert.pem")[1]).toHaveAttribute("aria-invalid", "true");

    const twin = [heldFile("twin.txt", "x"), heldFile("twin.txt", "y")];
    select(container, ...twin.map((held) => held.file));
    for (const held of twin) await held.land();
    await waitFor(() => expect(rows("twin.txt")).toHaveLength(2));
    expect(
      screen.getAllByRole("alert").map((alert) => alert.textContent),
    ).toEqual([
      'Duplicate key "cert.pem" is not allowed.',
      'Duplicate key "twin.txt" is not allowed.',
    ]);
    expect(saveButton()).toBeDisabled();
  });

  it("marks an upload whose name a padded row or a masked saved file holds", async () => {
    const { user, container } = await edit();
    const first = heldFile("cert.pem", "first");
    select(container, first.file);
    await first.land();
    const name = (await screen.findByDisplayValue(
      "cert.pem",
    )) as HTMLInputElement;
    await user.clear(name);
    await user.type(name, "  key.pem ");

    const padded = heldFile("key.pem", "second");
    const masked = heldFile("token.txt", "replacement");
    select(container, padded.file, masked.file);
    await padded.land();
    await masked.land();
    // The matcher trims, so the padded row counts with the upload.
    await waitFor(() => expect(rows("key.pem")).toHaveLength(2));
    expect(rows("token.txt")).toHaveLength(2);
    expect(
      screen.getAllByRole("alert").map((alert) => alert.textContent),
    ).toEqual([
      'Duplicate key "key.pem" is not allowed.',
      'Duplicate key "token.txt" is not allowed.',
    ]);
    expect(revealFile).not.toHaveBeenCalled();
  });

  it("accepts an upload under the name of a file staged for deletion", async () => {
    const { user, container } = await edit();
    const saved = screen.getByDisplayValue("token.txt");
    const row = saved.closest("li, tr, div[data-row], div")!.parentElement!;
    await user.click(
      within(row).getAllByRole("button", { name: /delete|remove/i })[0],
    );
    const replacement = heldFile("token.txt", "new-token");
    select(container, replacement.file);
    await replacement.land();
    await waitFor(() =>
      expect(screen.getAllByDisplayValue("token.txt").length).toBeGreaterThan(
        0,
      ),
    );
    expect(await savedFiles(user)).toEqual(
      expect.arrayContaining([{ name: "token.txt", content: "new-token" }]),
    );
  });

  it("drops a read that finishes after Cancel, even once a new Edit is open", async () => {
    const { user, container } = await edit();
    const late = heldFile("late.txt", "late");
    select(container, late.file);
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    await user.click(await editFiles());
    await late.land();
    const fresh = heldFile("fresh.txt", "fresh");
    select(container, fresh.file);
    await fresh.land();
    await waitFor(() => expect(rows("fresh.txt")).toHaveLength(1));
    expect(rows("late.txt")).toHaveLength(0);
  });

  it("ignores a read that finishes after the editor is gone", async () => {
    const { container, unmount } = await edit();
    const late = heldFile("late.txt", "late");
    select(container, late.file);
    unmount();
    await late.land();
    expect(save).not.toHaveBeenCalled();
  });

  // w4/808: Render's Upload files reads every file with readAsText, which
  // turns each byte that is not UTF-8 into U+FFFD, and adds it with no check,
  // so a binary file is a row Save takes, altered. w8-routine/029 skipped it
  // with a notice.
  it("adds a file that is not UTF-8 text beside a text file from the same selection, and saves both", async () => {
    const { user, container } = await edit();
    const good = heldFile("good.txt", "ok");
    const binary = new File(["x"], "keystore.p12");
    Object.defineProperty(binary, "arrayBuffer", {
      value: () =>
        Promise.resolve(new Uint8Array([0x30, 0x82, 0xff, 0xfe]).buffer),
    });
    select(container, binary, good.file);
    await good.land();
    await waitFor(() => expect(rows("good.txt")).toHaveLength(1));
    expect(rows("keystore.p12")).toHaveLength(1);
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(saveButton()).toBeEnabled();
    expect(await savedFiles(user)).toEqual(
      expect.arrayContaining([
        { name: "keystore.p12", content: "0\uFFFD\uFFFD\uFFFD" },
        { name: "good.txt", content: "ok" },
      ]),
    );
  });

  // Render's loop reads the files one after another inside one try, so a file
  // that cannot be read ends the selection: the files before it are added and
  // the rest left out, with no message.
  it("ends the selection at a file that cannot be read, keeping the files before it", async () => {
    const { container } = await edit();
    const broken = new File(["x"], "broken.txt");
    Object.defineProperty(broken, "arrayBuffer", {
      value: () => Promise.reject(new DOMException("gone", "NotReadableError")),
    });
    select(
      container,
      textFile("before.txt", "1"),
      broken,
      textFile("after.txt", "2"),
    );
    await waitFor(() => expect(rows("before.txt")).toHaveLength(1));
    expect(rows("broken.txt")).toHaveLength(0);
    expect(rows("after.txt")).toHaveLength(0);
    expect(saveButton()).toBeEnabled();
  });
});

// w4/815: Render's Upload files reads a file with readAsText, whose decode
// consumes one leading byte-order mark; w4/285 had kept it as content.
describe("ServiceEnvironmentEditor uploaded file contents (w4/815)", () => {
  function bytesFile(name: string, bytes: number[]) {
    const file = new File([new Uint8Array(bytes)], name);
    Object.defineProperty(file, "arrayBuffer", {
      value: () => Promise.resolve(new Uint8Array(bytes).buffer),
    });
    return file;
  }
  const utf8 = (text: string) => Array.from(new TextEncoder().encode(text));
  const BOM = [0xef, 0xbb, 0xbf];

  it("saves each upload's text without its leading byte-order mark, as Render's readAsText reads it", async () => {
    const user = userEvent.setup();
    const { container } = renderEditor();
    await user.click(await editFiles());
    const input = container.querySelector<HTMLInputElement>(
      'input[type="file"][multiple]',
    )!;
    fireEvent.change(input, {
      target: {
        files: [
          bytesFile("bom.txt", [...BOM, ...utf8("qa-bom\n")]),
          bytesFile("twice.txt", [...BOM, ...BOM, ...utf8("x")]),
          bytesFile("crlf.txt", utf8("one\r\ntwo\r\n")),
          bytesFile("inner.txt", utf8("a\uFEFFb")),
          bytesFile("empty.txt", []),
        ],
      },
    });
    expect(await screen.findByDisplayValue("empty.txt")).toBeInTheDocument();
    expect(
      screen.queryByText(/upload it base64-encoded/),
    ).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Save and deploy" }));
    await waitFor(() => expect(save).toHaveBeenCalled());
    const saved = save.mock.calls[0][1].secretFiles;
    expect(saved).toEqual([
      { name: "bom.txt", content: "qa-bom\n" },
      { name: "twice.txt", content: "\uFEFFx" },
      { name: "crlf.txt", content: "one\r\ntwo\r\n" },
      { name: "inner.txt", content: "a\uFEFFb" },
      { name: "empty.txt", content: "" },
    ]);
  });

  // w4/808: as Render's readAsText reads them. Each invalid byte is U+FFFD,
  // a NUL stays, and a UTF-16 byte-order mark picks UTF-16 and is dropped.
  it("saves invalid UTF-8, NUL bytes and UTF-16 text as Render's readAsText reads them", async () => {
    const user = userEvent.setup();
    const { container } = renderEditor();
    await user.click(await editFiles());
    const input = container.querySelector<HTMLInputElement>(
      'input[type="file"][multiple]',
    )!;
    fireEvent.change(input, {
      target: {
        files: [
          bytesFile("bad.bin", [...BOM, 0xff, 0xfe]),
          bytesFile("nul.txt", [0x61, 0x00, 0x62]),
          bytesFile("le.txt", [0xff, 0xfe, 0x6f, 0x00, 0x6b, 0x00]),
          bytesFile("be.txt", [0xfe, 0xff, 0x00, 0x6f, 0x00, 0x6b]),
          bytesFile("cut.der", [0x30, 0x82, 0x01]),
        ],
      },
    });
    expect(await screen.findByDisplayValue("cut.der")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Save and deploy" }));
    await waitFor(() => expect(save).toHaveBeenCalled());
    expect(save.mock.calls[0][1].secretFiles).toEqual([
      { name: "bad.bin", content: "\uFFFD\uFFFD" },
      { name: "nul.txt", content: "a\0b" },
      { name: "le.txt", content: "ok" },
      { name: "be.txt", content: "ok" },
      { name: "cut.der", content: "0\uFFFD\u0001" },
    ]);
  });
});

// w4/286: the generator judged names by the raw key text while validation and
// the save patch trim it, so a padded existing key let it add a duplicate that
// disabled Save.
describe("ServiceEnvironmentEditor generated secret names (w4/286)", () => {
  async function generate(user: ReturnType<typeof userEvent.setup>) {
    await user.click(
      screen.getByRole("button", { name: "More ways to add a variable" }),
    );
    await user.click(
      await screen.findByRole("menuitem", { name: "Generated secret" }),
    );
  }
  const keys = () =>
    screen
      .getAllByRole<HTMLInputElement>("textbox")
      .map((input) => input.value)
      .filter((value) => /NEW_SECRET/.test(value));

  it("skips a name an existing padded key already holds, and the draft stays saveable", async () => {
    envKeys = [{ id: "NEW_SECRET", key: "NEW_SECRET", managedBy: "" }];
    const user = userEvent.setup();
    renderEditor();
    await user.click(await editVars());
    const existing = screen.getByDisplayValue("NEW_SECRET");
    await user.clear(existing);
    await user.type(existing, " NEW_SECRET ");

    await generate(user);
    expect(keys()).toEqual([" NEW_SECRET ", "NEW_SECRET_2"]);
    expect(
      screen.queryByText(/variable key must be unique/i),
    ).not.toBeInTheDocument();
    const submit = screen.getByRole("button", { name: "Save and deploy" });
    expect(submit).toBeEnabled();

    await user.click(submit);
    await waitFor(() => expect(save).toHaveBeenCalled());
    // Only the generated key is written; the padded row is the same saved key.
    const { envVars } = save.mock.calls[0][1];
    expect(envVars).toHaveLength(1);
    expect(envVars[0].key).toBe("NEW_SECRET_2");
    expect(envVars[0].value).toMatch(/^[0-9a-f]{32}$/);
  });

  it("walks past padded suffixes in order", async () => {
    envKeys = [
      { id: "NEW_SECRET", key: "NEW_SECRET", managedBy: "" },
      { id: "NEW_SECRET_2", key: "NEW_SECRET_2", managedBy: "" },
    ];
    const user = userEvent.setup();
    renderEditor();
    await user.click(await editVars());
    const second = screen.getByDisplayValue("NEW_SECRET_2");
    await user.clear(second);
    await user.type(second, "NEW_SECRET_2  ");

    await generate(user);
    await generate(user);
    expect(keys()).toEqual([
      "NEW_SECRET",
      "NEW_SECRET_2  ",
      "NEW_SECRET_3",
      "NEW_SECRET_4",
    ]);
    expect(
      screen.getByRole("button", { name: "Save and deploy" }),
    ).toBeEnabled();
  });

  it("still starts at NEW_SECRET, and treats a different-case key as another name", async () => {
    envKeys = [{ id: "new_secret", key: "new_secret", managedBy: "" }];
    const user = userEvent.setup();
    renderEditor();
    await user.click(await editVars());
    await generate(user);
    expect(screen.getByDisplayValue("NEW_SECRET")).toBeInTheDocument();
    expect(screen.queryByDisplayValue("NEW_SECRET_2")).not.toBeInTheDocument();
  });
});

// w4/628 named each file an upload left out. As on Render, none is left out
// now: each becomes a row its own rules mark (w4/776, w4/792, w4/804, w4/808).
describe("ServiceEnvironmentEditor mixed uploads (w4/628)", () => {
  it("adds every file of a selection, each marked by its own rule", async () => {
    const { container } = renderEditor();
    await userEvent.setup().click(await editFiles());
    const input = container.querySelector<HTMLInputElement>(
      'input[type="file"][multiple]',
    )!;
    const file = (name: string, bytes: number[], size?: number) => {
      const f = new File([new Uint8Array(bytes)], name, { type: "text/plain" });
      Object.defineProperty(f, "arrayBuffer", {
        value: vi.fn().mockResolvedValue(new Uint8Array(bytes).buffer),
      });
      if (size !== undefined) Object.defineProperty(f, "size", { value: size });
      return f;
    };
    const text = (value: string) => [...new TextEncoder().encode(value)];
    fireEvent.change(input, {
      target: {
        files: [
          file("plain.txt", text("ok")),
          file("my key.pem", text("key")),
          file("big.txt", text("x"), 10 * 1024 * 1024 + 1),
          file("bin.p12", [0x30, 0x82, 0xff, 0xfe]),
          file("plain.txt", text("again")),
        ],
      },
    });

    await waitFor(() =>
      expect(screen.getAllByDisplayValue("plain.txt")).toHaveLength(2),
    );
    expect(screen.getByDisplayValue("my key.pem")).toBeInTheDocument();
    expect(screen.getByDisplayValue("big.txt")).toBeInTheDocument();
    expect(screen.getByDisplayValue("bin.p12")).toBeInTheDocument();
    expect(
      screen.getByText('Duplicate key "plain.txt" is not allowed.'),
    ).toBeInTheDocument();
  });
});

// A text file whose read resolves at once with its UTF-8 bytes.
function textFile(name: string, text: string) {
  const file = new File([text], name, { type: "text/plain" });
  Object.defineProperty(file, "arrayBuffer", {
    value: () =>
      Promise.resolve(new TextEncoder().encode(text).buffer as ArrayBuffer),
  });
  return file;
}

// w4/800: Render's Upload files adds a file of any size and leaves the limit to
// the save, so a file over 1 MiB becomes a row the limit rule marks; the
// upload used to skip it with the notice.
describe("ServiceEnvironmentEditor upload of a file over the 1 MiB limit (w4/800)", () => {
  it("adds it beside a small file, marks it with the limit message and saves once it is removed", async () => {
    const user = userEvent.setup();
    const { container } = renderEditor();
    await user.click(await editFiles());
    const large = textFile("large.txt", "x".repeat(1_100_000));
    expect(large.size).toBe(1_100_000);
    fireEvent.change(
      container.querySelector<HTMLInputElement>(
        'input[type="file"][multiple]',
      )!,
      { target: { files: [large, textFile("small.txt", "small")] } },
    );

    const big = await screen.findByDisplayValue("large.txt");
    expect(big).toHaveAttribute("aria-invalid", "true");
    expect(screen.getByDisplayValue("small.txt")).toBeInTheDocument();
    // The limit rule marks every file the save would write while the set is
    // over 1 MiB, as it does for typed contents.
    const limit =
      "Secret files are limited to 500 per service or group, and their combined size to 1 MiB.";
    expect(
      screen.getAllByRole("alert").map((alert) => alert.textContent),
    ).toEqual([limit, limit]);
    const saveButton = screen.getByRole("button", { name: "Save and deploy" });
    expect(saveButton).toBeDisabled();

    await user.click(
      screen.getByRole("button", { name: "Delete secret file large.txt" }),
    );
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(saveButton).toBeEnabled();
    await user.click(saveButton);
    await waitFor(() => expect(save).toHaveBeenCalled());
    expect(save.mock.calls[0][1].secretFiles).toEqual([
      { name: "small.txt", content: "small" },
    ]);
  });
});

// w4/804: Render's Upload files reads and adds a file of any size, so a file
// over the editor's 10 MiB read guard is added too, as a row holding no
// contents that counts its size; the upload used to skip it with the notice.
describe("ServiceEnvironmentEditor upload of a file over the 10 MiB read guard (w4/804)", () => {
  // An 11 MiB text file whose contents must never be read.
  function unreadableFile(name: string) {
    const file = new File(["x"], name, { type: "text/plain" });
    Object.defineProperty(file, "size", { value: 11 * 1024 * 1024 });
    const read = vi.fn(() => Promise.reject(new Error("read")));
    for (const method of ["arrayBuffer", "text", "stream", "slice"]) {
      Object.defineProperty(file, method, { value: read });
    }
    return { file, read };
  }

  async function uploadLarge(user: ReturnType<typeof userEvent.setup>) {
    const { container } = renderEditor();
    await user.click(await editFiles());
    const large = unreadableFile("large.txt");
    fireEvent.change(
      container.querySelector<HTMLInputElement>(
        'input[type="file"][multiple]',
      )!,
      { target: { files: [large.file, textFile("small.txt", "small")] } },
    );
    await screen.findByDisplayValue("large.txt");
    return large;
  }

  it("adds it unread beside a small file, marks it with the limit message and saves once it is removed", async () => {
    const user = userEvent.setup();
    const large = await uploadLarge(user);

    expect(large.read).not.toHaveBeenCalled();
    expect(screen.getByDisplayValue("large.txt")).toHaveAttribute(
      "aria-invalid",
      "true",
    );
    expect(screen.getByDisplayValue("small.txt")).toBeInTheDocument();
    const limit =
      "Secret files are limited to 500 per service or group, and their combined size to 1 MiB.";
    expect(
      screen.getAllByRole("alert").map((alert) => alert.textContent),
    ).toEqual([limit, limit]);
    const saveButton = screen.getByRole("button", { name: "Save and deploy" });
    expect(saveButton).toBeDisabled();

    // Its contents dialog says why it holds nothing; closing it unchanged
    // keeps the row marked, never an empty file ready to save.
    await user.click(
      screen.getByRole("button", { name: "Edit contents of large.txt" }),
    );
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByRole("textbox")).toHaveValue("");
    expect(within(dialog).getByRole("textbox")).toHaveAccessibleDescription(
      "This file is larger than 10 MiB, so its contents were not read. Remove it, or replace its contents here.",
    );
    await user.click(within(dialog).getByRole("button", { name: "Done" }));
    expect(saveButton).toBeDisabled();
    expect(screen.getAllByRole("alert")).toHaveLength(2);

    await user.click(
      screen.getByRole("button", { name: "Delete secret file large.txt" }),
    );
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(saveButton).toBeEnabled();
    await user.click(saveButton);
    await waitFor(() => expect(save).toHaveBeenCalled());
    expect(save.mock.calls[0][1].secretFiles).toEqual([
      { name: "small.txt", content: "small" },
    ]);
    expect(large.read).not.toHaveBeenCalled();
  });

  it("saves the contents typed in place of the unread file", async () => {
    const user = userEvent.setup();
    await uploadLarge(user);
    await user.click(
      screen.getByRole("button", { name: "Edit contents of large.txt" }),
    );
    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByRole("textbox"), "replaced");
    await user.click(within(dialog).getByRole("button", { name: "Done" }));

    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    const saveButton = screen.getByRole("button", { name: "Save and deploy" });
    expect(saveButton).toBeEnabled();
    await user.click(saveButton);
    await waitFor(() => expect(save).toHaveBeenCalled());
    expect(save.mock.calls[0][1].secretFiles).toEqual([
      { name: "large.txt", content: "replaced" },
      { name: "small.txt", content: "small" },
    ]);
  });
});

// w4/792: Render's Upload files adds a file whose name breaks the file-name
// rule and lets the rule mark it, so it is renamed in place; w4/628 skipped it.
describe("ServiceEnvironmentEditor upload of a name the rule refuses (w4/792)", () => {
  it("adds it beside a valid file, marks it with Render's message and saves once renamed", async () => {
    const user = userEvent.setup();
    const { container } = renderEditor();
    await user.click(await editFiles());
    fireEvent.change(
      container.querySelector<HTMLInputElement>(
        'input[type="file"][multiple]',
      )!,
      {
        target: {
          files: [textFile("my key.pem", "key"), textFile("valid.pem", "cert")],
        },
      },
    );

    const bad = await screen.findByDisplayValue("my key.pem");
    expect(bad).toHaveAttribute("aria-invalid", "true");
    expect(screen.getByDisplayValue("valid.pem")).toHaveAttribute(
      "aria-invalid",
      "false",
    );
    expect(screen.getByRole("alert")).toHaveTextContent(
      "File names must consist of alphabetic characters, digits, '_', '-', or '.', and must start with a letter or '.'.",
    );
    const saveButton = screen.getByRole("button", { name: "Save and deploy" });
    expect(saveButton).toBeDisabled();

    await user.clear(bad);
    await user.type(bad, "my-key.pem");
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(saveButton).toBeEnabled();
    await user.click(saveButton);
    await waitFor(() => expect(save).toHaveBeenCalled());
    expect(save.mock.calls[0][1].secretFiles).toEqual(
      expect.arrayContaining([
        { name: "my-key.pem", content: "key" },
        { name: "valid.pem", content: "cert" },
      ]),
    );
  });
});

// w4/m739: the Export menu writes Render's format and offers Render's third
// item, and a .env pasted into a Key field becomes rows, as Render's editor does.
describe("ServiceEnvironmentEditor as Render's editor", () => {
  beforeEach(() => {
    envKeys = [
      { id: "PATH_WIN", key: "PATH_WIN", managedBy: "" },
      { id: "PORT", key: "PORT", managedBy: "" },
    ];
    const values: Record<string, string> = {
      PATH_WIN: "C:\\Users\\me",
      PORT: "8080",
    };
    revealEnv.mockImplementation(async (key: string) => values[key]);
  });

  it("downloads Render's format with a final newline and copies it without one", async () => {
    const user = userEvent.setup();
    renderEditor();
    await user.click(await screen.findByRole("button", { name: "Export" }));
    await user.click(screen.getByRole("menuitem", { name: "Download .env" }));
    await waitFor(() =>
      expect(downloadTextFile).toHaveBeenCalledWith(
        "web.env",
        "PATH_WIN='C:\\Users\\me'\nPORT=8080\n",
      ),
    );

    await user.click(screen.getByRole("button", { name: "Export" }));
    await user.click(screen.getByRole("menuitem", { name: "Copy env vars" }));
    await waitFor(() =>
      expect(toastSuccess).toHaveBeenCalledWith("Environment copied"),
    );
    expect(await navigator.clipboard.readText()).toBe(
      "PATH_WIN='C:\\Users\\me'\nPORT=8080",
    );
  });

  it("opens New Environment Group with the variables, in neither the URL nor the navigation's state", async () => {
    const user = userEvent.setup();
    renderEditor();
    await user.click(await screen.findByRole("button", { name: "Export" }));
    const items = screen
      .getAllByRole("menuitem")
      .map((item) => item.textContent?.trim());
    expect(items).toEqual([
      "Copy env vars",
      "Download .env",
      "Create environment group",
    ]);
    await user.click(
      screen.getByRole("menuitem", { name: "Create environment group" }),
    );

    const page = await screen.findByRole("status", {
      name: "New Environment Group",
    });
    const { href, state, handed } = JSON.parse(page.textContent ?? "{}");
    expect(href).toBe("/new/env-group");
    expect(handed).toEqual({
      envVars: [
        { key: "PATH_WIN", value: "C:\\Users\\me" },
        { key: "PORT", value: "8080" },
      ],
      secretFiles: [],
    });
    expect(state.envGroupHandoff).toEqual(expect.any(String));
    expect(JSON.stringify(state)).not.toMatch(/PATH_WIN|Users|8080/);
    // The secret files stay behind, as on Render.
    expect(revealFile).not.toHaveBeenCalled();
  });

  it("keeps Create environment group from a role that cannot create, with its reason", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "CONTRIBUTOR", canCreate: false }),
    );
    const user = userEvent.setup();
    renderEditor();
    await user.click(await screen.findByRole("button", { name: "Export" }));
    const item = screen.getByRole("menuitem", {
      name: "Create environment group",
    });
    expect(item).toHaveAttribute("aria-disabled", "true");
    await user.click(item);
    expect(revealEnv).not.toHaveBeenCalled();
    expect(
      screen.queryByRole("status", { name: "New Environment Group" }),
    ).toBeNull();
  });

  it("turns a .env pasted into a new row's Key into one row per variable", async () => {
    const user = userEvent.setup();
    renderEditor();
    await user.click(await editVars());
    await user.click(screen.getByRole("button", { name: "Add variable" }));
    const keys = screen.getAllByRole("textbox", { name: "Key" });
    await user.click(keys[keys.length - 1]);
    await user.paste('A=1\nexport B="two words"\nC: 3');

    expect(
      screen
        .getAllByRole("textbox", { name: "Key" })
        .map((key) => (key as HTMLInputElement).value),
    ).toEqual(["PATH_WIN", "PORT", "A", "B", "C"]);
    expect(screen.getByRole("textbox", { name: "Value for B" })).toHaveValue(
      "two words",
    );

    await user.click(screen.getByRole("button", { name: "Save and deploy" }));
    await waitFor(() =>
      expect(save).toHaveBeenCalledWith(
        "web",
        {
          envVars: [
            { key: "A", value: "1" },
            { key: "B", value: "two words" },
            { key: "C", value: "3" },
          ],
          secretFiles: [],
        },
        "deploy",
      ),
    );
  });

  // w4/772: as on Render, the paste adds a row for every variable, the key
  // the editor holds included, and marks the repeat until one is removed.
  it("stages a saved row a paste replaces for removal, and adds a key the editor holds as a repeat", async () => {
    const user = userEvent.setup();
    renderEditor();
    await user.click(await editVars());
    const [pathKey] = screen.getAllByRole("textbox", { name: "Key" });
    await user.click(pathKey);
    await user.paste("PORT=9090\nNEW=x\nOTHER=y");

    // PATH_WIN is staged for removal (with its Undo), and every pasted
    // variable is added after the saved PORT.
    expect(screen.getByText("Will be removed")).toBeInTheDocument();
    const keys = screen.getAllByRole("textbox", { name: "Key" });
    expect(keys.map((key) => (key as HTMLInputElement).value)).toEqual([
      "PORT",
      "PORT",
      "NEW",
      "OTHER",
    ]);
    expect(screen.getByRole("alert")).toHaveTextContent(
      'Duplicate key "PORT" is not allowed.',
    );
    expect(keys[0]).toHaveAttribute("aria-invalid", "false");
    expect(keys[1]).toHaveAttribute("aria-invalid", "true");
    const submit = screen.getByRole("button", { name: "Save and deploy" });
    expect(submit).toBeDisabled();

    await user.click(screen.getAllByRole("button", { name: "Delete PORT" })[0]);
    expect(screen.queryByRole("alert")).toBeNull();
    await user.click(submit);
    await waitFor(() =>
      expect(save).toHaveBeenCalledWith(
        "web",
        {
          envVars: [
            { key: "PATH_WIN", delete: true },
            { key: "PORT", value: "9090" },
            { key: "NEW", value: "x" },
            { key: "OTHER", value: "y" },
          ],
          secretFiles: [],
        },
        "deploy",
      ),
    );
  });

  // w4/776: Render's Delete, which a paste ends with, removes only a new row
  // with nothing in it; any other row is struck through with Restore.
  it("strikes a new row a paste replaces through with Undo when it had text, and drops an empty one", async () => {
    const user = userEvent.setup();
    renderEditor();
    await user.click(await editVars());
    await user.click(screen.getByRole("button", { name: "Add variable" }));
    let keys = screen.getAllByRole("textbox", { name: "Key" });
    await user.type(keys[2], "DRAFT");
    await user.type(
      screen.getByRole("textbox", { name: "Value for DRAFT" }),
      "typed",
    );
    keys = screen.getAllByRole("textbox", { name: "Key" });
    await user.click(keys[2]);
    await user.paste("A=1");

    // The typed row stays in the list, struck through, with Undo.
    expect(screen.getByText("DRAFT")).toHaveClass("line-through");
    expect(screen.getByText("Will be removed")).toBeInTheDocument();
    expect(
      screen
        .getAllByRole("textbox", { name: "Key" })
        .map((key) => (key as HTMLInputElement).value),
    ).toEqual(["PATH_WIN", "PORT", "A"]);

    await user.click(screen.getByRole("button", { name: "Undo" }));
    expect(
      screen.getByRole("textbox", { name: "Value for DRAFT" }),
    ).toHaveValue("typed");
    await user.click(screen.getByRole("button", { name: "Delete DRAFT" }));
    expect(screen.getByText("Will be removed")).toBeInTheDocument();

    // An empty new row goes at once, by Delete or by a paste.
    await user.click(screen.getByRole("button", { name: "Add variable" }));
    keys = screen.getAllByRole("textbox", { name: "Key" });
    await user.click(keys[keys.length - 1]);
    await user.paste("B=2");
    expect(screen.getAllByText("Will be removed")).toHaveLength(1);
    await user.click(screen.getByRole("button", { name: "Add variable" }));
    await user.click(screen.getAllByRole("button", { name: "Delete" }).at(-1)!);
    expect(screen.getAllByText("Will be removed")).toHaveLength(1);
    expect(
      screen
        .getAllByRole("textbox", { name: "Key" })
        .map((key) => (key as HTMLInputElement).value),
    ).toEqual(["PATH_WIN", "PORT", "A", "B"]);

    // The struck-through new row is never sent.
    await user.click(screen.getByRole("button", { name: "Save and deploy" }));
    await waitFor(() =>
      expect(save).toHaveBeenCalledWith(
        "web",
        {
          envVars: [
            { key: "A", value: "1" },
            { key: "B", value: "2" },
          ],
          secretFiles: [],
        },
        "deploy",
      ),
    );
  });

  // w4/772: Render's Import from .env drops the new rows nothing was typed
  // into, then adds every variable as a row of its own, a key the editor
  // holds and one the file repeats included.
  it("imports a key the editor holds as a second row, marked until one is removed", async () => {
    const user = userEvent.setup();
    renderEditor();
    await user.click(await editVars());
    await user.click(screen.getByRole("button", { name: "Add variable" }));
    await user.click(
      screen.getByRole("button", { name: "More ways to add a variable" }),
    );
    await user.click(
      await screen.findByRole("menuitem", { name: "Import from .env" }),
    );
    await user.click(screen.getByRole("textbox", { name: "Dotenv contents" }));
    await user.paste("PORT=9090\nX=1\nX=2");
    await user.click(screen.getByRole("button", { name: "Add variables" }));

    const keys = screen.getAllByRole("textbox", { name: "Key" });
    expect(keys.map((key) => (key as HTMLInputElement).value)).toEqual([
      "PATH_WIN",
      "PORT",
      "PORT",
      "X",
      "X",
    ]);
    expect(
      screen.getAllByRole("alert").map((alert) => alert.textContent),
    ).toEqual([
      'Duplicate key "PORT" is not allowed.',
      'Duplicate key "X" is not allowed.',
    ]);
    expect(
      keys.map((key) => key.getAttribute("aria-invalid") === "true"),
    ).toEqual([false, false, true, false, true]);
    const submit = screen.getByRole("button", { name: "Save and deploy" });
    expect(submit).toBeDisabled();

    await user.click(screen.getAllByRole("button", { name: "Delete PORT" })[0]);
    await user.click(screen.getAllByRole("button", { name: "Delete X" })[0]);
    expect(screen.queryByRole("alert")).toBeNull();
    await user.click(submit);
    await waitFor(() =>
      expect(save).toHaveBeenCalledWith(
        "web",
        {
          envVars: [
            { key: "PORT", value: "9090" },
            { key: "X", value: "2" },
          ],
          secretFiles: [],
        },
        "deploy",
      ),
    );
  });

  // w4/772: Render's File name field takes a pasted .env as the Key field
  // does: a file row for every variable, named by its key, in place of the
  // row pasted into.
  it("turns a .env pasted into a File name into one secret file per variable", async () => {
    fileNames = [{ id: "token.txt", name: "token.txt" }];
    const user = userEvent.setup();
    renderEditor();
    await user.click(await editFiles());
    await user.click(screen.getByRole("button", { name: "Add secret file" }));
    const names = screen.getAllByRole("textbox", { name: "File name" });
    await user.click(names[names.length - 1]);
    await user.paste('cert.pem="line one\nline two"\ntoken.txt=fresh');

    const files = screen.getAllByRole("textbox", { name: "File name" });
    expect(files.map((name) => (name as HTMLInputElement).value)).toEqual([
      "token.txt",
      "cert.pem",
      "token.txt",
    ]);
    expect(screen.getByRole("alert")).toHaveTextContent(
      'Duplicate key "token.txt" is not allowed.',
    );

    await user.click(
      screen.getAllByRole("button", {
        name: "Delete secret file token.txt",
      })[0],
    );
    await user.click(screen.getByRole("button", { name: "Save and deploy" }));
    await waitFor(() =>
      expect(save).toHaveBeenCalledWith(
        "web",
        {
          envVars: [],
          secretFiles: [
            { name: "cert.pem", content: "line one\nline two" },
            { name: "token.txt", content: "fresh" },
          ],
        },
        "deploy",
      ),
    );
  });

  it("pastes a plain file name as text", async () => {
    fileNames = [];
    const user = userEvent.setup();
    renderEditor();
    await user.click(
      await screen.findByRole("button", { name: "Add secret file" }),
    );
    const name = screen.getByRole("textbox", { name: "File name" });
    await user.click(name);
    await user.paste("cert.pem");
    expect(name).toHaveValue("cert.pem");
    expect(screen.getAllByRole("textbox", { name: "File name" })).toHaveLength(
      1,
    );
  });

  it("pastes a plain key name as text", async () => {
    const user = userEvent.setup();
    renderEditor();
    await user.click(await editVars());
    await user.click(screen.getByRole("button", { name: "Add variable" }));
    const keys = screen.getAllByRole("textbox", { name: "Key" });
    await user.click(keys[keys.length - 1]);
    await user.paste("DATABASE_URL");
    expect(keys[keys.length - 1]).toHaveValue("DATABASE_URL");
    expect(screen.getAllByRole("textbox", { name: "Key" })).toHaveLength(3);
  });

  it.each([
    ["1FOO", "x", "must not start with a digit"],
    ["_", "x", "Key must not be a single underscore or single period."],
    [".", "x", "Key must not be a single underscore or single period."],
    ["SPACES", "   ", "Value cannot be only whitespace"],
  ])(
    "refuses %j = %j with Render's message and holds Save",
    async (key, value, message) => {
      const user = userEvent.setup();
      renderEditor();
      await user.click(await editVars());
      await user.click(screen.getByRole("button", { name: "Add variable" }));
      const keys = screen.getAllByRole("textbox", { name: "Key" });
      await user.type(keys[keys.length - 1], key);
      const field = screen.getAllByRole("textbox", { name: /^Value/ }).at(-1)!;
      await user.click(field);
      await user.paste(value);
      expect(await screen.findByRole("alert")).toHaveTextContent(message);
      expect(
        screen.getByRole("button", { name: "Save and deploy" }),
      ).toBeDisabled();
    },
  );

  it("refuses a secret file named 1.txt with Render's message", async () => {
    fileNames = [];
    const user = userEvent.setup();
    renderEditor();
    await user.click(
      await screen.findByRole("button", { name: "Add secret file" }),
    );
    await user.type(
      screen.getByRole("textbox", { name: "File name" }),
      "1.txt",
    );
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "must start with a letter or '.'",
    );
  });
});

// w4/771: the words around the .env are Render's. Download .env saves
// `<name>.env` and its toast names the file; a blank key or file name reads
// "Required" and a repeated one names itself.
describe("ServiceEnvironmentEditor in Render's words (w4/771)", () => {
  it("downloads <service name>.env and names the file in its toast", async () => {
    const user = userEvent.setup();
    renderEditor({ serviceName: "my-api" });
    await user.click(await screen.findByRole("button", { name: "Export" }));
    await user.click(screen.getByRole("menuitem", { name: "Download .env" }));
    await waitFor(() =>
      expect(toastSuccess).toHaveBeenCalledWith("Downloaded my-api.env"),
    );
    expect(downloadTextFile).toHaveBeenCalledWith(
      "my-api.env",
      "ALPHA=ALPHA-value\nBETA=BETA-value\n",
    );
  });

  it("names the file after the id until the service's name has loaded", async () => {
    const user = userEvent.setup();
    renderEditor();
    await user.click(await screen.findByRole("button", { name: "Export" }));
    await user.click(screen.getByRole("menuitem", { name: "Download .env" }));
    await waitFor(() =>
      expect(toastSuccess).toHaveBeenCalledWith("Downloaded web.env"),
    );
    expect(downloadTextFile).toHaveBeenCalledWith(
      "web.env",
      expect.any(String),
    );
  });

  // Render marks each repeat, not the row that held the key first (w4/772).
  it("names a repeated key on the repeat, and Save waits", async () => {
    const user = userEvent.setup();
    renderEditor();
    await user.click(await editVars());
    await user.click(screen.getByRole("button", { name: "Add variable" }));
    const keys = screen.getAllByRole("textbox", { name: "Key" });
    await user.type(keys[keys.length - 1]!, " ALPHA ");

    const alerts = await screen.findAllByRole("alert");
    expect(alerts.map((alert) => alert.textContent)).toEqual([
      'Duplicate key "ALPHA" is not allowed.',
    ]);
    expect(keys[0]).toHaveAttribute("aria-invalid", "false");
    expect(keys[keys.length - 1]).toHaveAttribute("aria-invalid", "true");
    expect(
      screen.getByRole("button", { name: "Save and deploy" }),
    ).toBeDisabled();
  });

  it("gives a secret file name the same two messages", async () => {
    const user = userEvent.setup();
    renderEditor();
    await user.click(await editFiles());
    await user.click(screen.getByRole("button", { name: "Add secret file" }));
    const names = screen.getAllByRole("textbox", { name: "File name" });
    const added = names[names.length - 1]!;

    await user.type(added, "token.txt");
    const alerts = await screen.findAllByRole("alert");
    expect(alerts.map((alert) => alert.textContent)).toEqual([
      'Duplicate key "token.txt" is not allowed.',
    ]);
    expect(names[0]).toHaveAttribute("aria-invalid", "false");

    await user.clear(added);
    await user.tab();
    expect(await screen.findByRole("alert")).toHaveTextContent(/^Required$/);
    expect(added).toHaveAttribute("aria-invalid", "true");
  });

  // The editor's rebuild forces a source build (RebuildService), which the
  // operator refuses while the workspace's pipeline minutes are spent — the
  // save stands with a rollout error. Like Manual Build, Manual Deploy and
  // Trigger Build (w3/108), the rebuild item is disabled with Render's notice
  // ahead of any other reason. Save only and Save and deploy, which rerun the
  // served build, stay available.
  describe("pipeline minutes spent", () => {
    it("disables Save, rebuild, and deploy with Render's notice", async () => {
      vi.mocked(usePipelineMinutesExceeded).mockReturnValue(true);
      const user = userEvent.setup();
      renderEditor({ service: REPO_SERVICE });
      await user.click(await editVars());
      await replaceSavedValue(
        user,
        screen.getAllByRole("textbox", { name: /Value for / })[0],
        "replacement",
      );
      // Auto-Deploy puts the rebuild on the main button, which waits too.
      expect(
        screen.getByRole("button", { name: "Save, rebuild, and deploy" }),
      ).toBeDisabled();
      await user.click(
        screen.getByRole("button", { name: "Environment save options" }),
      );
      const rebuild = screen.getByRole("menuitem", {
        name: "Save, rebuild, and deploy",
      });
      expect(rebuild).toHaveAttribute("aria-disabled", "true");
      await user.hover(rebuild);
      const notice = await screen.findByRole("tooltip");
      expect(notice).toHaveTextContent(
        "You’ve used up the maximum number of pipeline minutes specified by your spend limit.Learn more.",
      );
      expect(
        within(notice).getByRole("link", { name: "pipeline minutes" }),
      ).toHaveAttribute("href", "/workspace/settings#build-pipeline");
      expect(
        within(notice).getByRole("link", { name: "Learn more" }),
      ).toHaveAttribute(
        "href",
        "https://bex.co/docs/platform/free-and-plan-limits#usage-runs-out",
      );
      // A click on the disabled item selects nothing; the menu stays open.
      await user.click(rebuild);
      expect(save).not.toHaveBeenCalled();
      // Save and deploy reruns the served build, so it stays available.
      await user.click(
        screen.getByRole("menuitem", { name: "Save and deploy" }),
      );
      await waitFor(() =>
        expect(save).toHaveBeenCalledWith(
          "web",
          {
            envVars: [{ key: "ALPHA", value: "replacement" }],
            secretFiles: [],
          },
          "deploy",
        ),
      );
    });
  });
  // w1/m700: Render's save choices depend on the kind of service
  // (VariablesActionButtons `xt`), and the main button runs the first with
  // Auto-Deploy on and "Save only" with it off (`St`).
  describe("Render's save choices", () => {
    async function openDraft(user: ReturnType<typeof userEvent.setup>) {
      await user.click(await editVars());
      await replaceSavedValue(
        user,
        screen.getAllByRole("textbox", { name: /Value for / })[0],
        "replacement",
      );
    }
    async function menuLabels(user: ReturnType<typeof userEvent.setup>) {
      await user.click(
        screen.getByRole("button", { name: "Environment save options" }),
      );
      const labels = screen
        .getAllByRole("menuitem")
        .map((item) => item.textContent);
      await user.keyboard("{Escape}");
      return labels;
    }

    it.each<[string, EditorService, string, string[], string]>([
      [
        "a repository-built web service with Auto-Deploy on",
        REPO_SERVICE,
        "Save, rebuild, and deploy",
        ["Save, rebuild, and deploy", "Save and deploy", "Save only"],
        "rebuild",
      ],
      [
        "a repository-built background worker with Auto-Deploy off",
        { ...REPO_SERVICE, type: "background_worker", autoDeploy: false },
        "Save only",
        ["Save, rebuild, and deploy", "Save and deploy", "Save only"],
        "save_only",
      ],
      [
        "an image-backed private service",
        { ...IMAGE_SERVICE, type: "private_service" },
        "Save and deploy",
        ["Save and deploy", "Save only"],
        "deploy",
      ],
      [
        "a service built from a build source with Auto-Deploy on",
        {
          ...IMAGE_SERVICE,
          imagePath: null,
          buildSourceId: "bds-1",
          autoDeploy: true,
        },
        "Save and deploy",
        ["Save and deploy", "Save only"],
        "deploy",
      ],
      [
        // It has no repository, but its Auto-Deploy is its owner's choice,
        // not an image-backed default (w1/m700's production walk).
        "a service built from a build source with Auto-Deploy off",
        {
          ...IMAGE_SERVICE,
          imagePath: null,
          buildSourceId: "bds-1",
          autoDeploy: false,
        },
        "Save only",
        ["Save and deploy", "Save only"],
        "save_only",
      ],
      [
        // Its deploy rebuilds the site, as Render's BUILD_AND_DEPLOY does.
        "a static site with Auto-Deploy on",
        { ...REPO_SERVICE, type: "static_site" },
        "Save and deploy",
        ["Save and deploy", "Save only"],
        "deploy",
      ],
      [
        "a repository-built cron job with Auto-Deploy on",
        { ...REPO_SERVICE, type: "cron_job" },
        "Save, rebuild, and apply on next run",
        [
          "Save, rebuild, and apply on next run",
          "Save and apply on next run",
          "Save only",
        ],
        "rebuild",
      ],
      [
        "an image-backed cron job",
        { ...IMAGE_SERVICE, type: "cron_job" },
        "Save and apply on next run",
        ["Save and apply on next run", "Save only"],
        "deploy",
      ],
    ])(
      "offers %s Render's choices and runs its default",
      async (_kind, service, main, menu, mode) => {
        save.mockResolvedValue({
          envVarKeys: [],
          secretFileNames: [],
          rolledOut: true,
        });
        const user = userEvent.setup();
        renderEditor({ service });
        await openDraft(user);
        expect(await menuLabels(user)).toEqual(menu);
        await user.click(screen.getByRole("button", { name: main }));
        await waitFor(() => expect(save).toHaveBeenCalledTimes(1));
        expect(save.mock.calls[0][2]).toBe(mode);
      },
    );

    // Render's split button draws its mode's icon beside each choice (`Mt`,
    // w1/209), hidden from assistive technology: the label names it.
    it("marks each choice with its mode's icon", async () => {
      const user = userEvent.setup();
      renderEditor({ service: REPO_SERVICE });
      await openDraft(user);
      await user.click(
        screen.getByRole("button", { name: "Environment save options" }),
      );
      expect(menuItemIcons()).toEqual([
        ["Save, rebuild, and deploy", "lucide-hammer", "true"],
        ["Save and deploy", "lucide-rocket", "true"],
        ["Save only", "lucide-clock", "true"],
      ]);
    });

    it("runs a choice picked from the menu at once and keeps it on the main button", async () => {
      save.mockResolvedValue({
        envVarKeys: [],
        secretFileNames: [],
        rolledOut: true,
      });
      const user = userEvent.setup();
      renderEditor({ service: REPO_SERVICE });
      await openDraft(user);
      await user.click(
        screen.getByRole("button", { name: "Environment save options" }),
      );
      await user.click(screen.getByRole("menuitem", { name: "Save only" }));
      await waitFor(() => expect(save).toHaveBeenCalledTimes(1));
      expect(save.mock.calls[0][2]).toBe("save_only");
      // The next edit's main button is the one picked.
      await openDraft(user);
      await user.click(screen.getByRole("button", { name: "Save only" }));
      await waitFor(() => expect(save).toHaveBeenCalledTimes(2));
      expect(save.mock.calls[1][2]).toBe("save_only");
    });
  });
});

// w1/208: after a save, Render's Environment page opens what the save
// started (`JO`), and only while the owner is still on the page
// (`isSamePath`): a service its deploy, a cron job only its rebuild ("Save,
// rebuild, and apply on next run"); "Save only" opens nothing.
describe("ServiceEnvironmentEditor opens what a save started (w1/208)", () => {
  // bex-api answers the deploy a deploying or rebuild save started, and none
  // for Save only.
  function answerStarted() {
    save.mockImplementation(async (_id: string, _patch: unknown, mode) => ({
      envVarKeys: [],
      secretFileNames: [],
      rolledOut: mode !== "save_only",
      rolloutError: null,
      deployId: mode === "save_only" ? null : "dep-started",
      buildId: null,
    }));
  }
  async function saveWith(
    user: ReturnType<typeof userEvent.setup>,
    choice: string,
  ) {
    await user.click(await editVars());
    await replaceSavedValue(
      user,
      screen.getAllByRole("textbox", { name: /Value for / })[0],
      "replacement",
    );
    await user.click(
      screen.getByRole("button", { name: "Environment save options" }),
    );
    await user.click(screen.getByRole("menuitem", { name: choice }));
    await waitFor(() => expect(save).toHaveBeenCalledTimes(1));
  }
  // The editor is back in its read view, and the page did not move.
  async function stays(router: { state: { location: { pathname: string } } }) {
    expect(await editVars()).toBeEnabled();
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 0));
    });
    expect(router.state.location.pathname).toBe("/");
    expect(screen.queryByLabelText("Landed on")).toBeNull();
  }

  it.each<[string, string, EditorService, string]>([
    [
      "an image-backed web service",
      "Save and deploy",
      IMAGE_SERVICE,
      "/services/web/deploys/dep-started",
    ],
    [
      "a repository-built web service",
      "Save, rebuild, and deploy",
      REPO_SERVICE,
      "/services/web/deploys/dep-started",
    ],
    [
      "a repository-built web service",
      "Save and deploy",
      REPO_SERVICE,
      "/services/web/deploys/dep-started",
    ],
    [
      "a private service",
      "Save and deploy",
      { ...IMAGE_SERVICE, type: "private_service" },
      "/services/web/deploys/dep-started",
    ],
    [
      "a background worker",
      "Save, rebuild, and deploy",
      { ...REPO_SERVICE, type: "background_worker" },
      "/services/web/deploys/dep-started",
    ],
    [
      "a static site",
      "Save and deploy",
      { ...REPO_SERVICE, type: "static_site" },
      "/static/web/deploys/dep-started",
    ],
    [
      "a cron job",
      "Save, rebuild, and apply on next run",
      { ...REPO_SERVICE, type: "cron_job" },
      "/services/web/deploys/dep-started",
    ],
  ])("opens %s's deploy after %s", async (_kind, choice, service, landing) => {
    answerStarted();
    const user = userEvent.setup();
    const { router } = renderEditor({ service });
    await saveWith(user, choice);
    expect(await screen.findByLabelText("Landed on")).toHaveTextContent(
      landing,
    );
    expect(router.state.location.pathname).toBe(landing);
    // The save is over: no draft is kept to restore on the way back.
    expect(
      Object.keys(window.sessionStorage).filter((key) =>
        key.includes("env:web"),
      ),
    ).toEqual([]);
  });

  it.each<[string, EditorService, string]>([
    [
      "a cron job's Save and apply on next run",
      { ...REPO_SERVICE, type: "cron_job" },
      "Save and apply on next run",
    ],
    ["a web service's Save only", REPO_SERVICE, "Save only"],
    ["an image-backed web service's Save only", IMAGE_SERVICE, "Save only"],
    [
      "a static site's Save only",
      { ...REPO_SERVICE, type: "static_site" },
      "Save only",
    ],
    [
      "a cron job's Save only",
      { ...REPO_SERVICE, type: "cron_job" },
      "Save only",
    ],
  ])("stays on the page after %s", async (_case, service, choice) => {
    answerStarted();
    const user = userEvent.setup();
    const { router } = renderEditor({ service });
    await saveWith(user, choice);
    await stays(router);
  });

  // "Save only" opens nothing even were a deploy answered: Render opens a
  // deploy only for a choice that deploys.
  it("opens nothing after Save only whatever the answer", async () => {
    save.mockResolvedValue({
      envVarKeys: [],
      secretFileNames: [],
      rolledOut: false,
      deployId: "dep-started",
    });
    const user = userEvent.setup();
    const { router } = renderEditor({ service: IMAGE_SERVICE });
    await saveWith(user, "Save only");
    await stays(router);
  });

  it("stays when the rebuild was refused, and warns why", async () => {
    save.mockResolvedValue({
      envVarKeys: [],
      secretFileNames: [],
      rolledOut: false,
      rolloutError: "Billing is suspended for this workspace.",
      deployId: null,
    });
    const user = userEvent.setup();
    const { router } = renderEditor({ service: REPO_SERVICE });
    await saveWith(user, "Save, rebuild, and deploy");
    await waitFor(() =>
      expect(toastWarning).toHaveBeenCalledWith(
        "Updated environment variables for this web service.",
        expect.objectContaining({
          description:
            "We weren't able to trigger a deploy. Billing is suspended for this workspace.",
        }),
      ),
    );
    await stays(router);
  });

  it("opens nothing once the owner has left the page", async () => {
    let answer!: (value: unknown) => void;
    save.mockImplementation(
      () =>
        new Promise((resolve) => {
          answer = resolve;
        }),
    );
    const user = userEvent.setup();
    const { router } = renderEditor({ service: IMAGE_SERVICE });
    await saveWith(user, "Save and deploy");
    // The owner leaves while the save is in flight, past the unsaved-changes
    // guard.
    await act(async () => {
      router.history.push("/elsewhere");
    });
    await user.click(
      await screen.findByRole("button", { name: "Discard and leave" }),
    );
    expect(await screen.findByLabelText("Landed on")).toHaveTextContent(
      "/elsewhere",
    );
    await act(async () => {
      answer({
        envVarKeys: [],
        secretFileNames: [],
        rolledOut: true,
        deployId: "dep-started",
      });
      await new Promise((resolve) => setTimeout(resolve, 0));
    });
    expect(router.state.location.pathname).toBe("/elsewhere");
  });
});

// w4/793: Render's Environment save (`Rce` in its `index` chunk, read
// 2026-12-06) toasts "Updated <environment variables|secret files> for this
// <kind>.", then "Triggering a <deploy|build>." when the choice's label says
// deploy or rebuild (`bt`). When the deploy was refused it warns, until
// dismissed, "We weren't able to trigger a <deploy|build>. <reason>",
// "deploy" when the label names neither.
describe("ServiceEnvironmentEditor in Render's save toast (w4/793)", () => {
  function answer(
    rolloutError: string | null = null,
    refuse: string | null = null,
  ) {
    save.mockImplementation(async (_id: string, _patch: unknown, mode) => ({
      envVarKeys: [],
      secretFileNames: [],
      rolledOut: mode !== "save_only" && mode !== refuse,
      rolloutError: mode === refuse ? rolloutError : null,
      deployId: null,
    }));
  }
  async function editValue(user: ReturnType<typeof userEvent.setup>) {
    await user.click(await editVars());
    await replaceSavedValue(
      user,
      screen.getAllByRole("textbox", { name: /Value for / })[0],
      "replacement",
    );
  }
  async function pick(
    user: ReturnType<typeof userEvent.setup>,
    choice: string,
  ) {
    await user.click(
      screen.getByRole("button", { name: "Environment save options" }),
    );
    await user.click(screen.getByRole("menuitem", { name: choice }));
    await waitFor(() => expect(save).toHaveBeenCalledTimes(1));
  }

  it.each<[string, string, EditorService, string | undefined]>([
    [
      "Updated environment variables for this web service.",
      "Save, rebuild, and deploy",
      REPO_SERVICE,
      "Triggering a deploy.",
    ],
    [
      "Updated environment variables for this private service.",
      "Save and deploy",
      { ...IMAGE_SERVICE, type: "private_service" },
      "Triggering a deploy.",
    ],
    [
      "Updated environment variables for this background worker.",
      "Save only",
      { ...REPO_SERVICE, type: "background_worker" },
      undefined,
    ],
    [
      "Updated environment variables for this cron job.",
      "Save, rebuild, and apply on next run",
      { ...REPO_SERVICE, type: "cron_job" },
      "Triggering a build.",
    ],
    // "Save and apply on next run" names neither a deploy nor a build.
    [
      "Updated environment variables for this cron job.",
      "Save and apply on next run",
      { ...REPO_SERVICE, type: "cron_job" },
      undefined,
    ],
    [
      "Updated environment variables for this static site.",
      "Save and deploy",
      { ...REPO_SERVICE, type: "static_site" },
      "Triggering a deploy.",
    ],
  ])("reads %s after %s", async (title, choice, service, description) => {
    answer();
    const user = userEvent.setup();
    renderEditor({ service });
    await editValue(user);
    await pick(user, choice);
    await waitFor(() =>
      expect(toastSuccess).toHaveBeenCalledWith(title, { description }),
    );
    expect(toastWarning).not.toHaveBeenCalled();
  });

  // Render's fallback for a kind it has no name for; bex's editor has no
  // kind until the service's read is in, and then offers one plain Save.
  it("names a service whose kind is not known yet", async () => {
    answer();
    const user = userEvent.setup();
    renderEditor({ service: null });
    await editValue(user);
    await user.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() =>
      expect(toastSuccess).toHaveBeenCalledWith(
        "Updated environment variables for this service.",
        { description: undefined },
      ),
    );
  });

  // Render saves each card on its own (w35/m1085): the Secret Files card's
  // Save always says secret files, and the Variables card's Save always says
  // environment variables even while Secret Files holds a pending draft.
  it("says secret files when saving the Secret Files card", async () => {
    answer();
    const user = userEvent.setup();
    renderEditor({ service: IMAGE_SERVICE });
    await user.click(await editFiles());
    await user.click(
      screen.getByRole("button", { name: "Delete secret file token.txt" }),
    );
    await user.click(
      within(await filesCard()).getByRole("button", {
        name: "Save and deploy",
      }),
    );
    await waitFor(() =>
      expect(toastSuccess).toHaveBeenCalledWith(
        "Updated secret files for this web service.",
        { description: "Triggering a deploy." },
      ),
    );
  });

  it("names each card in its own save toast when both drafts are open", async () => {
    answer();
    const user = userEvent.setup();
    renderEditor({ service: IMAGE_SERVICE });
    await editValue(user);
    await user.click(await editFiles());
    await user.click(
      screen.getByRole("button", { name: "Delete secret file token.txt" }),
    );
    await user.click(
      within(await varsCard()).getByRole("button", { name: "Save and deploy" }),
    );
    await waitFor(() =>
      expect(toastSuccess).toHaveBeenCalledWith(
        "Updated environment variables for this web service.",
        { description: "Triggering a deploy." },
      ),
    );
    await user.click(
      within(await filesCard()).getByRole("button", {
        name: "Save and deploy",
      }),
    );
    await waitFor(() =>
      expect(toastSuccess).toHaveBeenCalledWith(
        "Updated secret files for this web service.",
        { description: "Triggering a deploy." },
      ),
    );
  });

  it.each<[string, EditorService, string, string, string]>([
    [
      "a cron job's refused rebuild",
      { ...REPO_SERVICE, type: "cron_job" },
      "Save, rebuild, and apply on next run",
      "rebuild",
      "Updated environment variables for this cron job.\nWe weren't able to trigger a build. Pipeline minutes are spent",
    ],
    // A suspend that lands after the page read keeps a deploying save from
    // deploying; bex-api says why beside the save it kept.
    [
      "a web service's refused deploy",
      IMAGE_SERVICE,
      "Save and deploy",
      "deploy",
      "Updated environment variables for this web service.\nWe weren't able to trigger a deploy. Pipeline minutes are spent",
    ],
    // A refused "Save and apply on next run" says deploy, as Render's `C ??
    // "deploy"` does.
    [
      "a cron job's refused apply",
      { ...IMAGE_SERVICE, type: "cron_job" },
      "Save and apply on next run",
      "deploy",
      "Updated environment variables for this cron job.\nWe weren't able to trigger a deploy. Pipeline minutes are spent",
    ],
  ])("warns after %s", async (_case, service, choice, mode, expected) => {
    answer("pipeline minutes are spent", mode);
    const user = userEvent.setup();
    renderEditor({ service });
    await editValue(user);
    await pick(user, choice);
    const [title, description] = expected.split("\n");
    await waitFor(() =>
      expect(toastWarning).toHaveBeenCalledWith(title, {
        description,
        duration: Infinity,
        closeButton: true,
      }),
    );
    expect(toastSuccess).not.toHaveBeenCalled();
    expect(
      screen.queryByRole("button", { name: "Retry rollout" }),
    ).not.toBeInTheDocument();
  });

  // w3-routine/239: GraphQL answered a deploy it started with `rolloutError:
  // ""`, and the editor warned "We weren't able to trigger a deploy." over
  // the deploy page it opened. Only a reason is a refusal.
  it.each<[string, EditorService, boolean, string, string]>([
    [
      "a repository-built web service's menu Save and deploy",
      REPO_SERVICE,
      true,
      "Updated environment variables for this web service.",
      "/services/web/deploys/dep-started",
    ],
    [
      "a static site's main Save and deploy",
      { ...REPO_SERVICE, type: "static_site" },
      false,
      "Updated environment variables for this static site.",
      "/static/web/deploys/dep-started",
    ],
  ])(
    "opens the deploy %s started under Render's toast",
    async (_case, service, fromMenu, title, landing) => {
      save.mockResolvedValue({
        buildId: null,
        deployId: "dep-started",
        envVarKeys: ["ALPHA"],
        rolledOut: true,
        rolloutError: "",
        secretFileNames: [],
      });
      const user = userEvent.setup();
      renderEditor({ service });
      await editValue(user);
      if (fromMenu) {
        await pick(user, "Save and deploy");
      } else {
        await user.click(
          screen.getByRole("button", { name: "Save and deploy" }),
        );
      }
      expect(await screen.findByLabelText("Landed on")).toHaveTextContent(
        landing,
      );
      expect(save.mock.calls[0][2]).toBe("deploy");
      expect(toastSuccess).toHaveBeenCalledWith(title, {
        description: "Triggering a deploy.",
      });
      expect(toastWarning).not.toHaveBeenCalled();
    },
  );

  // A deploy save that changed nothing starts nothing and refuses nothing
  // (w4/216): Render's toast still follows the choice.
  it("reads Render's toast after a Save and deploy that changed nothing", async () => {
    save.mockResolvedValue({
      buildId: null,
      deployId: null,
      envVarKeys: ["ALPHA"],
      rolledOut: false,
      rolloutError: "",
      secretFileNames: [],
    });
    const user = userEvent.setup();
    renderEditor({ service: IMAGE_SERVICE });
    await editValue(user);
    await user.click(screen.getByRole("button", { name: "Save and deploy" }));
    await waitFor(() =>
      expect(toastSuccess).toHaveBeenCalledWith(
        "Updated environment variables for this web service.",
        { description: "Triggering a deploy." },
      ),
    );
    expect(toastWarning).not.toHaveBeenCalled();
  });

  it("warns with the suspended sentence when a suspend kept the deploy from starting", async () => {
    const SUSPENDED =
      "Saved. This service is suspended, so nothing was deployed. Resume it, then deploy to apply the changes.";
    save.mockResolvedValue({
      buildId: null,
      deployId: null,
      envVarKeys: ["ALPHA"],
      rolledOut: false,
      rolloutError: SUSPENDED,
      secretFileNames: [],
    });
    const user = userEvent.setup();
    renderEditor({ service: IMAGE_SERVICE });
    await editValue(user);
    await user.click(screen.getByRole("button", { name: "Save and deploy" }));
    await waitFor(() =>
      expect(toastWarning).toHaveBeenCalledWith(
        "Updated environment variables for this web service.",
        {
          description: `We weren't able to trigger a deploy. ${SUSPENDED}`,
          duration: Infinity,
          closeButton: true,
        },
      ),
    );
    expect(toastSuccess).not.toHaveBeenCalled();
  });
});

// Render's compact list (w1/178; `VariablesActionButtons`, list `yr`, read
// 2026-12-04): from 10 rows (`gr`) the rows scroll in a 490px box under the
// labels, with Show more / Show less under them; Edit opens the list, and
// leaving Edit, as Show less, compacts it and puts its top 200px (`_r`)
// below the top of the page's scroller.
describe("ServiceEnvironmentEditor with a long list (w1/178)", () => {
  const keys = (count: number) =>
    Array.from({ length: count }, (_, index) => ({
      id: `KEY_${index}`,
      key: `KEY_${index}`,
      managedBy: "",
    }));
  // The rows' box a list's button controls, and whether it is capped.
  const rowsOf = (button: HTMLElement) => {
    const id = button.getAttribute("aria-controls");
    const rows = id ? document.getElementById(id) : null;
    if (!rows) throw new Error("the button controls no rows");
    return rows;
  };
  const capped = (rows: HTMLElement) =>
    rows.classList.contains("max-h-[490px]") &&
    rows.classList.contains("overflow-y-auto");
  // The page's scroller at scrollTop 300 and 48px down the window, and the
  // variables list 900px down it: Render's scroll puts the list at 200px.
  function placeList(container: HTMLElement) {
    const scroller = container.querySelector<HTMLElement>("[data-page-scroll]");
    if (!scroller) throw new Error("no page scroller");
    const scrollTo = vi.fn();
    scroller.scrollTo = scrollTo as unknown as typeof scroller.scrollTo;
    scroller.scrollTop = 300;
    vi.spyOn(scroller, "getBoundingClientRect").mockReturnValue({
      top: 48,
    } as DOMRect);
    const head = screen.getAllByText("Key")[0];
    const list = head.closest<HTMLElement>("[id]");
    if (!list) throw new Error("no list element");
    vi.spyOn(list, "getBoundingClientRect").mockReturnValue({
      top: 900,
    } as DOMRect);
    return scrollTo;
  }
  const BACK_IN_VIEW = { top: 900 - 200 - 48 + 300, behavior: "instant" };

  it("keeps 9 rows whole with no button", async () => {
    envKeys = keys(9);
    renderEditor();
    expect(await screen.findByText("KEY_8")).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: /show (more|less)/i }),
    ).toBeNull();
    expect(document.querySelector(".max-h-\\[490px\\]")).toBeNull();
  });

  it("caps 10 rows under their labels and opens them with Show more", async () => {
    envKeys = keys(10);
    const user = userEvent.setup();
    const { container } = renderEditor({ pageScroll: true });
    const more = await screen.findByRole("button", { name: "Show more" });
    const rows = rowsOf(more);
    expect(capped(rows)).toBe(true);
    expect(more).toHaveAttribute("aria-expanded", "false");
    // Every row is in the box; the labels are not, so they stay put.
    expect(within(rows).getByText("KEY_9")).toBeInTheDocument();
    const head = screen.getAllByText("Key")[0].closest("[data-env-head]");
    expect(head).not.toBeNull();
    expect(rows.contains(head)).toBe(false);
    expect(head?.nextElementSibling).toBe(rows);
    // One file: the Secret Files list has no button of its own.
    expect(screen.getAllByRole("button", { name: /show more/i })).toHaveLength(
      1,
    );

    const scrollTo = placeList(container);
    await user.click(more);
    expect(capped(rows)).toBe(false);
    const less = screen.getByRole("button", { name: "Show less" });
    expect(less).toHaveAttribute("aria-expanded", "true");
    expect(scrollTo).not.toHaveBeenCalled();

    await user.click(less);
    expect(capped(rows)).toBe(true);
    expect(scrollTo).toHaveBeenCalledTimes(1);
    expect(scrollTo).toHaveBeenCalledWith(BACK_IN_VIEW);
  });

  it("opens the list in Edit, keeps the button, and Cancel compacts it and brings it back", async () => {
    envKeys = keys(10);
    const user = userEvent.setup();
    const { container } = renderEditor({ pageScroll: true });
    const rows = rowsOf(
      await screen.findByRole("button", { name: "Show more" }),
    );
    const scrollTo = placeList(container);

    await user.click(getEditVars());
    expect(capped(rows)).toBe(false);
    // Show less while editing compacts the draft's rows too.
    await user.click(screen.getByRole("button", { name: "Show less" }));
    expect(capped(rows)).toBe(true);
    expect(scrollTo).toHaveBeenCalledTimes(1);
    await user.click(screen.getByRole("button", { name: "Show more" }));
    expect(capped(rows)).toBe(false);

    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(getEditVars()).toBeInTheDocument();
    expect(capped(rows)).toBe(true);
    expect(scrollTo).toHaveBeenCalledTimes(2);
    expect(scrollTo).toHaveBeenLastCalledWith(BACK_IN_VIEW);
    // The next Edit opens it again: a flip lasts one edit.
    await user.click(getEditVars());
    expect(capped(rows)).toBe(false);
  });

  it("compacts the list after Save and brings it back", async () => {
    envKeys = keys(10);
    const user = userEvent.setup();
    const { container } = renderEditor({ pageScroll: true });
    const rows = rowsOf(
      await screen.findByRole("button", { name: "Show more" }),
    );
    const scrollTo = placeList(container);
    await user.click(getEditVars());
    await replaceSavedValue(
      user,
      screen.getAllByRole("textbox", { name: /Value for / })[0],
      "replacement",
    );
    await user.click(screen.getByRole("button", { name: "Save and deploy" }));
    await waitFor(() => expect(getEditVars()).toBeInTheDocument());
    expect(capped(rows)).toBe(true);
    expect(scrollTo).toHaveBeenCalledTimes(1);
    expect(scrollTo).toHaveBeenCalledWith(BACK_IN_VIEW);
  });

  it("counts the draft's rows, a new one included, and leaves a short list alone", async () => {
    envKeys = keys(9);
    const user = userEvent.setup();
    const { container } = renderEditor({ pageScroll: true });
    await user.click(await editVars());
    expect(
      screen.queryByRole("button", { name: /show (more|less)/i }),
    ).toBeNull();
    await user.click(screen.getByRole("button", { name: "Add variable" }));
    const less = await screen.findByRole("button", { name: "Show less" });
    expect(capped(rowsOf(less))).toBe(false);
    // Cancel drops the new row: nine again, nothing to compact or scroll to.
    const scroller = container.querySelector<HTMLElement>("[data-page-scroll]");
    const scrollTo = vi.fn();
    if (scroller)
      scroller.scrollTo = scrollTo as unknown as typeof scroller.scrollTo;
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(
      screen.queryByRole("button", { name: /show (more|less)/i }),
    ).toBeNull();
    expect(scrollTo).not.toHaveBeenCalled();
  });

  it("gives the Secret Files list its own box and button", async () => {
    fileNames = Array.from({ length: 10 }, (_, index) => ({
      id: `file-${index}.txt`,
      name: `file-${index}.txt`,
    }));
    const user = userEvent.setup();
    renderEditor();
    const more = await screen.findByRole("button", { name: "Show more" });
    const rows = rowsOf(more);
    expect(within(rows).getByText("file-9.txt")).toBeInTheDocument();
    expect(within(rows).queryByText("ALPHA")).toBeNull();
    await user.click(more);
    expect(capped(rows)).toBe(false);
  });

  // w35/m1085: each card edits on its own, so opening or leaving Edit on
  // Secret Files expands, compacts and brings back only the Secret Files list
  // even when Variables is also long.
  it("expands, compacts and scrolls only the card being edited when both lists are long", async () => {
    envKeys = keys(10);
    fileNames = Array.from({ length: 10 }, (_, index) => ({
      id: `file-${index}.txt`,
      name: `file-${index}.txt`,
    }));
    const user = userEvent.setup();
    const { container } = renderEditor({ pageScroll: true });
    const varsMore = within(await varsCard()).getByRole("button", {
      name: "Show more",
    });
    const filesMore = within(await filesCard()).getByRole("button", {
      name: "Show more",
    });
    const varRows = rowsOf(varsMore);
    const fileRows = rowsOf(filesMore);
    const scrollTo = placeList(container);
    const fileList = within(await filesCard())
      .getByText("File name")
      .closest<HTMLElement>("[id]")!;
    vi.spyOn(fileList, "getBoundingClientRect").mockReturnValue({
      top: 1400,
    } as DOMRect);

    await user.click(getEditFiles());
    expect(capped(fileRows)).toBe(false);
    expect(capped(varRows)).toBe(true);

    await user.click(
      within(await filesCard()).getByRole("button", { name: "Cancel" }),
    );
    expect(capped(fileRows)).toBe(true);
    expect(capped(varRows)).toBe(true);
    expect(scrollTo).toHaveBeenCalledTimes(1);
    expect(scrollTo).toHaveBeenLastCalledWith({
      top: 1400 - 200 - 48 + 300,
      behavior: "instant",
    });
  });
});

// w1/207: in Edit a saved value can be shown in its row, as Render's editor
// loads it, through the one audited reveal the read view uses.
describe("ServiceEnvironmentEditor saved values in Edit (w1/207)", () => {
  const value = (name: string) =>
    screen.getByRole("textbox", { name: `Value for ${name}` });

  it("keeps a value the read view shows, with no second reveal", async () => {
    const user = userEvent.setup();
    renderEditor();
    const alpha = (await screen.findByText("ALPHA")).closest("div");
    await user.click(within(alpha!).getByRole("button", { name: /^Reveal / }));
    expect(await screen.findByText("ALPHA-value")).toBeInTheDocument();

    await user.click(getEditVars());
    expect(value("ALPHA")).toHaveValue("ALPHA-value");
    expect(value("ALPHA")).not.toHaveAttribute("readonly");
    expect(value("BETA")).toHaveValue("");
    expect(revealEnv).toHaveBeenCalledTimes(1);
  });

  it("says a failed load, keeps the row masked, and loads again on Reveal", async () => {
    revealEnv.mockRejectedValueOnce(new Error("store unavailable"));
    const user = userEvent.setup();
    renderEditor();
    await user.click(await editVars());
    await user.click(value("ALPHA"));
    await waitFor(() =>
      expect(toastError).toHaveBeenCalledWith("Couldn't load the value."),
    );
    expect(value("ALPHA")).toHaveValue("");
    expect(value("ALPHA")).toHaveAttribute("readonly");

    await user.click(screen.getByRole("button", { name: "Reveal ALPHA" }));
    await waitFor(() => expect(value("ALPHA")).toHaveValue("ALPHA-value"));
    expect(revealEnv).toHaveBeenCalledTimes(2);
  });

  it("drops a load the edit that asked for it no longer waits for", async () => {
    let finish: (value: string) => void = () => undefined;
    revealEnv.mockImplementationOnce(
      () => new Promise<string>((resolve) => (finish = resolve)),
    );
    const user = userEvent.setup();
    renderEditor();
    await user.click(await editVars());
    await user.click(screen.getByRole("button", { name: "Reveal ALPHA" }));
    expect(screen.getByRole("button", { name: "Reveal ALPHA" })).toBeDisabled();
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    await user.click(getEditVars());

    await act(async () => finish("late-value"));
    expect(value("ALPHA")).toHaveValue("");
    expect(screen.queryByDisplayValue("late-value")).toBeNull();
    // This edit loads its own.
    await user.click(screen.getByRole("button", { name: "Reveal ALPHA" }));
    await waitFor(() => expect(value("ALPHA")).toHaveValue("ALPHA-value"));
    expect(revealEnv).toHaveBeenCalledTimes(2);
  });

  it("keeps a loaded value out of the tab's stored draft", async () => {
    sessionStorage.clear();
    const user = userEvent.setup();
    renderEditor();
    await user.click(await editVars());
    await user.click(screen.getByRole("button", { name: "Reveal ALPHA" }));
    await waitFor(() => expect(value("ALPHA")).toHaveValue("ALPHA-value"));
    await replaceSavedValue(user, value("BETA"), "typed-beta");

    const stored = sessionStorage.getItem("bex:reauth-draft:env:web");
    expect(stored).toContain("typed-beta");
    expect(stored).not.toContain("ALPHA-value");
    expect(stored).not.toContain("BETA-value");
  });

  it("masks loaded values again when the member may no longer read them", async () => {
    const user = userEvent.setup();
    renderEditor();
    await user.click(await editVars());
    await user.click(screen.getByRole("button", { name: "Reveal ALPHA" }));
    await waitFor(() => expect(value("ALPHA")).toHaveValue("ALPHA-value"));
    await replaceSavedValue(user, value("BETA"), "typed-beta");

    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ canViewSensitive: false }),
    );
    // The input event schedules the render that sees the refusal.
    await user.type(value("BETA"), "!");
    expect(value("ALPHA")).toHaveValue("");
    expect(value("ALPHA")).toHaveAttribute("placeholder", "Unchanged (masked)");
    expect(screen.getByRole("button", { name: "Reveal ALPHA" })).toBeDisabled();
    // What the member typed stays theirs.
    expect(value("BETA")).toHaveValue("typed-beta!");
  });
});

// Render's edit row (`H` in its `evcommon` chunk): Copy beside any value it
// shows or hides, Generate beside an empty one.
describe("ServiceEnvironmentEditor row controls in Edit (w1/255)", () => {
  const value = (name: string) =>
    screen.getByRole("textbox", { name: `Value for ${name}` });
  const control = (name: string) => screen.queryByRole("button", { name });

  async function edit() {
    const user = userEvent.setup();
    const view = renderEditor();
    await user.click(await editVars());
    // userEvent's own clipboard, spied on after setup installs it.
    const writeText = vi.spyOn(navigator.clipboard, "writeText");
    return { user, writeText, ...view };
  }

  /** A reveal the test answers when it chooses. */
  function heldReveal(mock: typeof revealEnv) {
    const held = {} as {
      resolve: (value: string) => void;
      reject: (err: Error) => void;
    };
    mock.mockImplementationOnce(
      () =>
        new Promise<string>((resolve, reject) =>
          Object.assign(held, { resolve, reject }),
        ),
    );
    return held;
  }

  it("copies a saved value through one reveal of that row, and leaves it masked", async () => {
    const { user, writeText } = await edit();
    expect(control("Copy ALPHA")).toBeEnabled();
    expect(control("Copy BETA")).toBeEnabled();
    expect(revealEnv).not.toHaveBeenCalled();

    await user.click(control("Copy ALPHA")!);
    await waitFor(() =>
      expect(toastSuccess).toHaveBeenCalledWith("ALPHA copied"),
    );
    expect(writeText).toHaveBeenCalledExactlyOnceWith("ALPHA-value");
    expect(revealEnv).toHaveBeenCalledExactlyOnceWith("ALPHA");
    expect(value("ALPHA")).toHaveValue("");
    expect(value("ALPHA")).toHaveAttribute("readonly");
    expect(control("Reveal ALPHA")).toBeEnabled();

    // Loaded now: neither a second copy nor Reveal asks again.
    await user.click(control("Copy ALPHA")!);
    await user.click(control("Reveal ALPHA")!);
    expect(value("ALPHA")).toHaveValue("ALPHA-value");
    expect(writeText).toHaveBeenCalledTimes(2);
    expect(revealEnv).toHaveBeenCalledTimes(1);
  });

  it("copies once the load the key's focus started arrives", async () => {
    const held = heldReveal(revealEnv);
    const { user, writeText } = await edit();
    await user.click(screen.getAllByRole("textbox", { name: "Key" })[0]);
    await user.click(control("Copy ALPHA")!);
    expect(writeText).not.toHaveBeenCalled();

    await act(async () => held.resolve("late"));
    expect(writeText).toHaveBeenCalledExactlyOnceWith("late");
    expect(revealEnv).toHaveBeenCalledTimes(1);
  });

  it("copies nothing when the load is refused or fails", async () => {
    revealEnv.mockRejectedValueOnce(
      codedGraphQLError("PROTECTED_ENVIRONMENT_ADMIN_REQUIRED"),
    );
    const { user, writeText } = await edit();
    await user.click(control("Copy ALPHA")!);
    await waitFor(() =>
      expect(toastError).toHaveBeenCalledWith(
        "This action is limited to admins.",
      ),
    );

    revealEnv.mockRejectedValueOnce(new Error("store unavailable"));
    await user.click(control("Copy ALPHA")!);
    await waitFor(() =>
      expect(toastError).toHaveBeenCalledWith("Couldn't load the value."),
    );
    expect(writeText).not.toHaveBeenCalled();
    expect(toastSuccess).not.toHaveBeenCalled();
  });

  it("copies nothing once the edit that asked has ended", async () => {
    const held = heldReveal(revealEnv);
    const { user, writeText } = await edit();
    await user.click(control("Copy ALPHA")!);
    await user.click(screen.getByRole("button", { name: "Cancel" }));

    await act(async () => held.resolve("late"));
    expect(writeText).not.toHaveBeenCalled();
    expect(toastSuccess).not.toHaveBeenCalled();
  });

  it("says so when the clipboard refuses a copy", async () => {
    const { user, writeText } = await edit();
    writeText.mockRejectedValueOnce(new Error("denied"));
    await user.click(control("Copy ALPHA")!);
    await waitFor(() =>
      expect(toastError).toHaveBeenCalledWith("Couldn't copy to clipboard"),
    );
  });

  it("offers an empty new row Generate, and a typed one Copy and Hide", async () => {
    const { user, writeText } = await edit();
    await user.click(screen.getByRole("button", { name: "Add variable" }));
    const field = screen.getByRole("textbox", { name: "Value" });
    expect(control("Generate")).toBeEnabled();
    expect(control("Copy")).toBeNull();
    expect(control("Hide")).toBeNull();
    expect(control("Reveal")).toBeNull();

    await user.type(field, "typed");
    expect(control("Generate")).toBeNull();
    await user.click(control("Copy")!);
    expect(writeText).toHaveBeenCalledExactlyOnceWith("typed");
    expect(toastSuccess).toHaveBeenCalledWith("Copied!");

    await user.click(control("Hide")!);
    expect(field).toHaveValue("");
    expect(field).toHaveAttribute("readonly");
    expect(field).toHaveAttribute("placeholder", "••••••••••••");
    // Hidden or shown, Copy takes what was typed.
    await user.click(control("Copy")!);
    expect(writeText).toHaveBeenLastCalledWith("typed");
    await user.click(control("Reveal")!);
    expect(field).toHaveValue("typed");

    // Emptied, it offers Generate again.
    await user.clear(field);
    expect(control("Generate")).toBeEnabled();
    expect(revealEnv).not.toHaveBeenCalled();
  });

  it("generates into the row asked, shown, and saves what it shows", async () => {
    const { user } = await edit();
    await user.click(screen.getByRole("button", { name: "Add variable" }));
    const keys = screen.getAllByRole("textbox", { name: "Key" });
    await user.type(keys[keys.length - 1], "SECRET");
    await user.click(control("Generate SECRET")!);

    const generated = (value("SECRET") as HTMLTextAreaElement).value;
    expect(generated).toMatch(/^[0-9a-f]{32}$/);
    expect(value("SECRET")).not.toHaveAttribute("readonly");
    expect(control("Hide SECRET")).toBeEnabled();
    expect(control("Copy SECRET")).toBeEnabled();
    expect(value("ALPHA")).toHaveValue("");

    await user.click(screen.getByRole("button", { name: "Save and deploy" }));
    expect(save.mock.calls[0][1].envVars).toEqual([
      { key: "SECRET", value: generated },
    ]);
  });

  it("offers Generate for a saved value that is cleared", async () => {
    const { user } = await edit();
    await loadSavedValue(user, value("ALPHA"));
    await user.clear(value("ALPHA"));
    expect(control("Copy ALPHA")).toBeNull();
    expect(control("Hide ALPHA")).toBeNull();
    await user.click(control("Generate ALPHA")!);
    expect(value("ALPHA")).not.toHaveValue("");
  });

  it("keeps a saved value's Copy from a member who may not read it", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ canViewSensitive: false }),
    );
    const { user, writeText } = await edit();
    expect(control("Copy ALPHA")).toBeDisabled();
    expect(control("Reveal ALPHA")).toBeDisabled();

    // What they type is theirs to copy and hide.
    await user.type(value("ALPHA"), "mine");
    await user.click(control("Copy ALPHA")!);
    expect(writeText).toHaveBeenCalledExactlyOnceWith("mine");
    await user.click(control("Hide ALPHA")!);
    expect(value("ALPHA")).toHaveValue("");
    expect(revealEnv).not.toHaveBeenCalled();
  });

  async function editFileCard() {
    const user = userEvent.setup();
    const view = renderEditor();
    await user.click(await editFiles());
    return { user, ...view };
  }

  const fileName = () => screen.getByRole("textbox", { name: "File name" });

  it("loads a saved file's contents once, on focusing its name", async () => {
    sessionStorage.clear();
    const { user } = await editFileCard();
    expect(revealFile).not.toHaveBeenCalled();
    await user.click(fileName());
    await waitFor(() =>
      expect(revealFile).toHaveBeenCalledExactlyOnceWith("token.txt"),
    );
    // No dialog opens, and neither another focus nor opening it asks again.
    expect(screen.queryByRole("dialog")).toBeNull();
    await user.tab();
    await user.click(fileName());
    await user.click(
      screen.getByRole("button", { name: "View contents of token.txt" }),
    );
    expect(
      within(screen.getByRole("dialog")).getByRole("textbox", {
        name: "Contents",
      }),
    ).toHaveValue("file-value");
    expect(revealFile).toHaveBeenCalledTimes(1);
    expect(revealEnv).not.toHaveBeenCalled();
    // Loaded to be shown, not changed: nothing to save or to keep.
    await user.click(
      within(screen.getByRole("dialog")).getByRole("button", { name: "Done" }),
    );
    expect(
      screen.getByRole("button", { name: "Save and deploy" }),
    ).toBeDisabled();
    expect(
      sessionStorage.getItem("bex:reauth-draft:env:web") ?? "",
    ).not.toContain("file-value");
  });

  it("opens the contents on the load the name's focus started", async () => {
    const held = heldReveal(revealFile);
    const { user } = await editFileCard();
    await user.click(fileName());
    await user.click(
      screen.getByRole("button", { name: "View contents of token.txt" }),
    );
    await act(async () => held.resolve("held-contents"));

    expect(
      within(screen.getByRole("dialog")).getByRole("textbox", {
        name: "Contents",
      }),
    ).toHaveValue("held-contents");
    expect(revealFile).toHaveBeenCalledTimes(1);
  });

  it("says a failed load of a file, and asks once from its dialog", async () => {
    revealFile.mockRejectedValue(new Error("store unavailable"));
    const { user } = await editFileCard();
    await user.click(fileName());
    await waitFor(() =>
      expect(toastError).toHaveBeenCalledWith(
        "Couldn't load this secret file's contents.",
      ),
    );
    expect(revealFile).toHaveBeenCalledTimes(1);

    await user.click(
      screen.getByRole("button", { name: "View contents of token.txt" }),
    );
    const dialog = screen.getByRole("dialog");
    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      "Couldn't load this secret file's contents.",
    );
    expect(within(dialog).getByRole("button", { name: "Done" })).toBeDisabled();
    expect(revealFile).toHaveBeenCalledTimes(2);
    expect(toastError).toHaveBeenCalledTimes(1);
  });

  it("loads nothing for a new file's name", async () => {
    fileNames = [];
    const user = userEvent.setup();
    renderEditor();
    await user.click(
      await screen.findByRole("button", { name: "Add secret file" }),
    );
    await user.click(fileName());
    expect(revealFile).not.toHaveBeenCalled();
  });

  it("keeps a file the read view shows, with no second reveal", async () => {
    const user = userEvent.setup();
    renderEditor();
    await user.click(
      await screen.findByRole("button", { name: "Reveal token.txt" }),
    );
    expect(await screen.findByText("file-value")).toBeInTheDocument();
    await user.click(await editFiles());
    await user.click(fileName());
    expect(revealFile).toHaveBeenCalledTimes(1);
  });
});

// w35/m1085: Variables and Secret Files each have their own Edit, draft,
// Cancel, Save and toast on a service's Environment page, matching Render.
describe("ServiceEnvironmentEditor independent cards (w35/m1085)", () => {
  beforeEach(() => {
    sessionStorage.clear();
  });

  it("opens only the card whose Edit was clicked, leaving the sibling in read mode", async () => {
    const user = userEvent.setup();
    renderEditor();

    // Existing secret files show Edit (not Add secret file) in read mode.
    const files = await filesCard();
    expect(within(files).getByRole("button", { name: "Edit" })).toBeEnabled();
    expect(
      within(files).queryByRole("button", { name: "Add secret file" }),
    ).toBeNull();

    // Editing Secret Files never opens Variables.
    await user.click(within(files).getByRole("button", { name: "Edit" }));
    expect(within(files).getByDisplayValue("token.txt")).toBeInTheDocument();
    expect(
      within(files).getByRole("button", { name: "Cancel" }),
    ).toBeInTheDocument();
    expect(
      within(files).getByRole("button", { name: "Save and deploy" }),
    ).toBeDisabled();
    const vars = await varsCard();
    expect(within(vars).getByRole("button", { name: "Edit" })).toBeEnabled();
    expect(within(vars).queryByRole("textbox", { name: "Key" })).toBeNull();
    expect(within(vars).queryByRole("button", { name: "Cancel" })).toBeNull();

    // Cancelling Secret Files leaves Variables untouched; editing Variables
    // never opens Secret Files.
    await user.click(within(files).getByRole("button", { name: "Cancel" }));
    expect(within(files).getByRole("button", { name: "Edit" })).toBeEnabled();

    await user.click(within(vars).getByRole("button", { name: "Edit" }));
    expect(
      within(vars).getByRole("textbox", { name: "Value for ALPHA" }),
    ).toBeInTheDocument();
    expect(
      within(vars).getByRole("button", { name: "Cancel" }),
    ).toBeInTheDocument();
    expect(within(files).getByRole("button", { name: "Edit" })).toBeEnabled();
    expect(
      within(files).queryByRole("textbox", { name: "File name" }),
    ).toBeNull();
    expect(within(files).queryByRole("button", { name: "Cancel" })).toBeNull();
  });

  it("starts an empty Secret Files card directly in edit mode without opening Variables (w35/006)", async () => {
    fileNames = [];
    const user = userEvent.setup();
    renderEditor();

    const files = await filesCard();
    expect(within(files).queryByRole("button", { name: "Edit" })).toBeNull();
    expect(
      within(files).getByRole("button", { name: "Upload files" }),
    ).toBeEnabled();
    expect(within(files).queryByRole("button", { name: "Cancel" })).toBeNull();
    await user.click(
      within(files).getByRole("button", { name: "Add secret file" }),
    );
    expect(
      within(files).getByRole("textbox", { name: "File name" }),
    ).toBeInTheDocument();
    expect(
      within(await varsCard()).getByRole("button", { name: "Edit" }),
    ).toBeEnabled();
    expect(screen.queryByRole("textbox", { name: "Key" })).toBeNull();
  });

  it("edits an existing secret file from the Secret Files card and saves with the page's save choices and toast", async () => {
    const user = userEvent.setup();
    renderEditor({ service: REPO_SERVICE });

    const files = await filesCard();
    await user.click(within(files).getByRole("button", { name: "Edit" }));
    const nameInput = within(files).getByDisplayValue("token.txt");
    await user.clear(nameInput);
    await user.type(nameInput, "auth.txt");
    await user.click(
      within(files).getByRole("button", { name: "View contents of auth.txt" }),
    );
    const dialog = await screen.findByRole("dialog");
    const contents = within(dialog).getByRole("textbox", { name: "Contents" });
    await waitFor(() => expect(contents).toHaveValue("file-value"));
    await user.clear(contents);
    await user.type(contents, "rotated-secret");
    await user.click(within(dialog).getByRole("button", { name: "Done" }));

    // Save choices match the repo-built web service, inside the Secret Files card.
    expect(
      within(files).getByRole("button", { name: "Save, rebuild, and deploy" }),
    ).toBeEnabled();
    await user.click(
      within(files).getByRole("button", { name: "Environment save options" }),
    );
    await user.click(screen.getByRole("menuitem", { name: "Save and deploy" }));

    await waitFor(() =>
      expect(save).toHaveBeenCalledWith(
        "web",
        {
          envVars: [],
          secretFiles: [
            { name: "token.txt", delete: true },
            { name: "auth.txt", content: "rotated-secret" },
          ],
        },
        "deploy",
      ),
    );
    expect(toastSuccess).toHaveBeenCalledWith(
      "Updated secret files for this web service.",
      { description: "Triggering a deploy." },
    );
    expect(within(files).getByRole("button", { name: "Edit" })).toBeEnabled();
  });

  it("gives a suspended service's Secret Files card a plain Save that deploys nothing", async () => {
    const user = userEvent.setup();
    renderEditor({ service: { ...REPO_SERVICE, suspended: true } });

    const files = await filesCard();
    await user.click(within(files).getByRole("button", { name: "Edit" }));
    await user.click(
      within(files).getByRole("button", {
        name: "Delete secret file token.txt",
      }),
    );
    expect(
      within(files).queryByRole("button", { name: "Environment save options" }),
    ).toBeNull();
    await user.click(within(files).getByRole("button", { name: "Save" }));

    await waitFor(() =>
      expect(save).toHaveBeenCalledWith(
        "web",
        { envVars: [], secretFiles: [{ name: "token.txt", delete: true }] },
        "save_only",
      ),
    );
    expect(toastSuccess).toHaveBeenCalledWith(
      "Updated secret files for this web service.",
      { description: undefined },
    );
  });

  it("saves one card while the other holds a pending draft, stays on the page, and saves the sibling next", async () => {
    save.mockImplementation(async (_id, _patch, mode) => ({
      envVarKeys: [],
      secretFileNames: [],
      rolledOut: mode !== "save_only",
      deployId: mode === "save_only" ? null : "dep-1",
    }));
    const user = userEvent.setup();
    const { router } = renderEditor({ service: IMAGE_SERVICE });
    const vars = await varsCard();
    const files = await filesCard();

    await user.click(within(vars).getByRole("button", { name: "Edit" }));
    await user.click(within(files).getByRole("button", { name: "Edit" }));

    await replaceSavedValue(
      user,
      within(vars).getByRole("textbox", { name: "Value for ALPHA" }),
      "alpha-next",
    );
    const fileInput = within(files).getByDisplayValue("token.txt");
    await user.clear(fileInput);
    await user.type(fileInput, "secret.txt");

    // Saving Variables writes only envVars, closes Variables, keeps Secret
    // Files open with its pending rename, and does not navigate away over it.
    await user.click(
      within(vars).getByRole("button", { name: "Save and deploy" }),
    );
    await waitFor(() => expect(save).toHaveBeenCalledTimes(1));
    expect(save).toHaveBeenNthCalledWith(
      1,
      "web",
      { envVars: [{ key: "ALPHA", value: "alpha-next" }], secretFiles: [] },
      "deploy",
    );
    expect(toastSuccess).toHaveBeenCalledWith(
      "Updated environment variables for this web service.",
      { description: "Triggering a deploy." },
    );
    expect(within(vars).getByRole("button", { name: "Edit" })).toBeEnabled();
    expect(within(files).getByDisplayValue("secret.txt")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/");

    // Saving Secret Files next writes only secretFiles, names secret files in
    // its toast, and now navigates to the deploy since no other draft is open.
    await user.click(
      within(files).getByRole("button", { name: "Save and deploy" }),
    );
    await waitFor(() => expect(save).toHaveBeenCalledTimes(2));
    expect(save).toHaveBeenNthCalledWith(
      2,
      "web",
      {
        envVars: [],
        secretFiles: [{ name: "secret.txt", fromName: "token.txt" }],
      },
      "deploy",
    );
    expect(toastSuccess).toHaveBeenCalledWith(
      "Updated secret files for this web service.",
      { description: "Triggering a deploy." },
    );
    expect(await screen.findByLabelText("Landed on")).toHaveTextContent(
      "/services/web/deploys/dep-1",
    );
  });

  it("isolates validation, cancel, and save failures between the two cards", async () => {
    const user = userEvent.setup();
    renderEditor();
    const vars = await varsCard();
    const files = await filesCard();

    await user.click(within(vars).getByRole("button", { name: "Edit" }));
    await user.click(within(files).getByRole("button", { name: "Edit" }));

    // An invalid variable key holds Variables' Save but does not block Secret Files.
    const keyInput = within(vars).getByDisplayValue("ALPHA");
    await user.clear(keyInput);
    await user.type(keyInput, "1BAD");
    expect(
      within(vars).getByRole("button", { name: "Save and deploy" }),
    ).toBeDisabled();

    const fileInput = within(files).getByDisplayValue("token.txt");
    await user.clear(fileInput);
    await user.type(fileInput, "renamed.txt");
    const filesSave = within(files).getByRole("button", {
      name: "Save and deploy",
    });
    expect(filesSave).toBeEnabled();

    // A failed Secret Files save reports only inside Secret Files.
    save.mockRejectedValueOnce(new Error("boom"));
    await user.click(filesSave);
    await waitFor(() =>
      expect(
        within(files).getByText(
          "Couldn't save secret files. Your draft is still here.",
        ),
      ).toBeInTheDocument(),
    );
    expect(within(vars).queryByText(/Your draft is still here/)).toBeNull();

    // Cancelling Variables leaves Secret Files' open draft intact.
    await user.click(within(vars).getByRole("button", { name: "Cancel" }));
    expect(within(vars).getByRole("button", { name: "Edit" })).toBeEnabled();
    expect(within(files).getByDisplayValue("renamed.txt")).toBeInTheDocument();

    // And a failed Variables save reports only inside Variables.
    await user.click(within(vars).getByRole("button", { name: "Edit" }));
    await replaceSavedValue(
      user,
      within(vars).getByRole("textbox", { name: "Value for ALPHA" }),
      "v2",
    );
    save.mockRejectedValueOnce(new Error("boom"));
    await user.click(
      within(vars).getByRole("button", { name: "Save and deploy" }),
    );
    await waitFor(() =>
      expect(
        within(vars).getByText(
          "Couldn't save environment variables. Your draft is still here.",
        ),
      ).toBeInTheDocument(),
    );
    expect(within(files).getByDisplayValue("renamed.txt")).toBeInTheDocument();
  });

  it("restores only the cards that held unsaved changes across a remount", async () => {
    const user = userEvent.setup();
    const first = renderEditor();

    await user.click(await editFiles());
    const fileInput = screen.getByDisplayValue("token.txt");
    await user.clear(fileInput);
    await user.type(fileInput, "pending.txt");

    first.unmount();
    renderEditor();
    expect(await screen.findByText("Restored unsaved changes")).toBeVisible();
    // Secret Files was restored; Variables stayed in read mode.
    expect(screen.getByDisplayValue("pending.txt")).toBeInTheDocument();
    expect(await editVars()).toBeEnabled();
    expect(screen.queryByRole("textbox", { name: "Key" })).toBeNull();
  });

  // w35/003: Render's comparator (`Intl.Collator(undefined, { numeric: true })`)
  // orders KEY_2 before KEY_10 and DB_URL before DBX in read and edit views.
  it("lists variables and secret files in natural order in read and edit views", async () => {
    envKeys = [
      { id: "DBX", key: "DBX", managedBy: "" },
      { id: "DB_URL", key: "DB_URL", managedBy: "" },
      { id: "KEY_10", key: "KEY_10", managedBy: "" },
      { id: "KEY_2", key: "KEY_2", managedBy: "" },
    ];
    fileNames = [
      { id: "DBX.pem", name: "DBX.pem" },
      { id: "DB_URL.pem", name: "DB_URL.pem" },
      { id: "KEY_10.pem", name: "KEY_10.pem" },
      { id: "KEY_2.pem", name: "KEY_2.pem" },
    ];
    const user = userEvent.setup();
    renderEditor();
    const vars = await varsCard();
    const files = await filesCard();

    expect(
      within(vars)
        .getAllByRole("button", { name: /^Reveal / })
        .map((button) => button.getAttribute("aria-label")),
    ).toEqual(["Reveal DB_URL", "Reveal DBX", "Reveal KEY_2", "Reveal KEY_10"]);
    expect(
      within(files)
        .getAllByRole("button", { name: /^Reveal / })
        .map((button) => button.getAttribute("aria-label")),
    ).toEqual([
      "Reveal DB_URL.pem",
      "Reveal DBX.pem",
      "Reveal KEY_2.pem",
      "Reveal KEY_10.pem",
    ]);

    await user.click(within(vars).getByRole("button", { name: "Edit" }));
    expect(
      within(vars)
        .getAllByRole("textbox", { name: "Key" })
        .map((input) => (input as HTMLInputElement).value),
    ).toEqual(["DB_URL", "DBX", "KEY_2", "KEY_10"]);

    await user.click(within(files).getByRole("button", { name: "Edit" }));
    expect(
      within(files)
        .getAllByRole("textbox", { name: "File name" })
        .map((input) => (input as HTMLInputElement).value),
    ).toEqual(["DB_URL.pem", "DBX.pem", "KEY_2.pem", "KEY_10.pem"]);
  });
});

// w35/006: Render's `Ct` starts an editable 0-row card directly in edit mode
// (`keys.length === 0 && editable ? "editing" : "idle"`), hides Save/Cancel
// while 0 rows are staged (`yr`), and stays in edit mode when Cancel or Save
// leaves 0 rows.
describe("ServiceEnvironmentEditor empty cards start in edit mode (w35/006)", () => {
  beforeEach(() => {
    sessionStorage.clear();
  });

  it("starts editable empty Variables and Secret Files cards directly in edit mode without a read-mode empty action", async () => {
    envKeys = [];
    fileNames = [];
    renderEditor();

    const vars = await varsCard();
    const files = await filesCard();

    expect(within(vars).queryByRole("button", { name: "Edit" })).toBeNull();
    expect(
      within(vars).getByRole("button", { name: "Add variable" }),
    ).toBeEnabled();
    expect(
      within(vars).getByRole("button", { name: "More ways to add a variable" }),
    ).toBeEnabled();
    expect(within(vars).getByRole("button", { name: "Export" })).toBeDisabled();
    expect(within(vars).queryByRole("button", { name: "Cancel" })).toBeNull();
    expect(
      within(
        vars.querySelector<HTMLElement>('[data-slot="card-content"]')!,
      ).queryByRole("button"),
    ).toBeNull();

    expect(within(files).queryByRole("button", { name: "Edit" })).toBeNull();
    expect(
      within(files).getByRole("button", { name: "Add secret file" }),
    ).toBeEnabled();
    expect(
      within(files).getByRole("button", { name: "Upload files" }),
    ).toBeEnabled();
    expect(within(files).queryByRole("button", { name: "Cancel" })).toBeNull();
    expect(
      within(
        files.querySelector<HTMLElement>('[data-slot="card-content"]')!,
      ).queryByRole("button"),
    ).toBeNull();
  });

  it("keeps empty cards in edit mode when Cancel discards added rows", async () => {
    envKeys = [];
    fileNames = [];
    const user = userEvent.setup();
    renderEditor();

    const vars = await varsCard();
    const files = await filesCard();

    await user.click(
      within(vars).getByRole("button", { name: "Add variable" }),
    );
    await user.type(within(vars).getByRole("textbox", { name: "Key" }), "FOO");
    expect(within(vars).getByRole("button", { name: "Cancel" })).toBeEnabled();
    await user.click(within(vars).getByRole("button", { name: "Cancel" }));
    expect(within(vars).queryByRole("textbox", { name: "Key" })).toBeNull();
    expect(within(vars).queryByRole("button", { name: "Cancel" })).toBeNull();
    expect(within(vars).queryByRole("button", { name: "Edit" })).toBeNull();
    expect(
      within(vars).getByRole("button", { name: "Add variable" }),
    ).toBeEnabled();

    await user.click(
      within(files).getByRole("button", { name: "Add secret file" }),
    );
    await user.type(
      within(files).getByRole("textbox", { name: "File name" }),
      "app.crt",
    );
    await user.click(within(files).getByRole("button", { name: "Cancel" }));
    expect(
      within(files).queryByRole("textbox", { name: "File name" }),
    ).toBeNull();
    expect(within(files).queryByRole("button", { name: "Cancel" })).toBeNull();
    expect(within(files).queryByRole("button", { name: "Edit" })).toBeNull();
    expect(
      within(files).getByRole("button", { name: "Add secret file" }),
    ).toBeEnabled();
  });

  it("stays in edit mode when Save deletes the last variable or last secret file", async () => {
    envKeys = [{ id: "ONLY_VAR", key: "ONLY_VAR", managedBy: "" }];
    fileNames = [{ id: "only.pem", name: "only.pem" }];
    const user = userEvent.setup();
    renderEditor();

    const vars = await varsCard();
    const files = await filesCard();

    await user.click(within(vars).getByRole("button", { name: "Edit" }));
    await user.click(
      within(vars).getByRole("button", { name: "Delete ONLY_VAR" }),
    );
    await user.click(
      within(vars).getByRole("button", { name: "Save and deploy" }),
    );
    await waitFor(() => expect(save).toHaveBeenCalledTimes(1));
    expect(within(vars).queryByRole("button", { name: "Edit" })).toBeNull();
    expect(within(vars).queryByRole("button", { name: "Cancel" })).toBeNull();
    expect(
      within(vars).getByRole("button", { name: "Add variable" }),
    ).toBeEnabled();

    await user.click(within(files).getByRole("button", { name: "Edit" }));
    await user.click(
      within(files).getByRole("button", {
        name: "Delete secret file only.pem",
      }),
    );
    await user.click(
      within(files).getByRole("button", { name: "Save and deploy" }),
    );
    await waitFor(() => expect(save).toHaveBeenCalledTimes(2));
    expect(within(files).queryByRole("button", { name: "Edit" })).toBeNull();
    expect(within(files).queryByRole("button", { name: "Cancel" })).toBeNull();
    expect(
      within(files).getByRole("button", { name: "Add secret file" }),
    ).toBeEnabled();
    expect(
      within(files).getByRole("button", { name: "Upload files" }),
    ).toBeEnabled();
  });

  it("returns to read mode when saving adds rows to an initially empty card", async () => {
    envKeys = [];
    fileNames = [];
    const user = userEvent.setup();
    renderEditor();

    const vars = await varsCard();
    await user.click(
      within(vars).getByRole("button", { name: "Add variable" }),
    );
    await user.type(
      within(vars).getByRole("textbox", { name: "Key" }),
      "NEW_KEY",
    );
    await user.type(
      within(vars).getByRole("textbox", { name: "Value for NEW_KEY" }),
      "val",
    );
    await user.click(
      within(vars).getByRole("button", { name: "Save and deploy" }),
    );
    await waitFor(() => expect(save).toHaveBeenCalledTimes(1));
    expect(within(vars).getByRole("button", { name: "Edit" })).toBeEnabled();
  });

  it("keeps empty cards out of edit mode for members who cannot write", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "CONTRIBUTOR", canCreate: false }),
    );
    envKeys = [];
    fileNames = [];
    renderEditor();

    const vars = await varsCard();
    const files = await filesCard();
    expect(within(vars).getByRole("button", { name: "Edit" })).toBeDisabled();
    expect(
      within(vars).queryByRole("button", { name: "Add variable" }),
    ).toBeNull();
    expect(
      within(files).queryByRole("button", { name: "Add secret file" }),
    ).toBeNull();
    expect(
      within(files).queryByRole("button", { name: "Upload files" }),
    ).toBeNull();
    expect(screen.queryByRole("status")).toBeNull();
  });

  it("enters edit mode once initial loading finishes with 0 rows and syncs untouched auto-drafts across polls", async () => {
    let version = 0;
    const listeners = new Set<() => void>();
    const bump = () => {
      version++;
      act(() => {
        for (const notify of listeners) notify();
      });
    };

    envKeys = [];
    fileNames = [];
    envKeysLoading = true;

    const root = createRootRoute();
    const route = createRoute({
      getParentRoute: () => root,
      path: "/",
      component: function LiveEditor() {
        useSyncExternalStore(
          (listener) => {
            listeners.add(listener);
            return () => listeners.delete(listener);
          },
          () => version,
        );
        return (
          <ServiceEnvironmentEditor serviceId="web" service={IMAGE_SERVICE} />
        );
      },
    });
    const router = createRouter({
      routeTree: root.addChildren([route]),
      history: createMemoryHistory({ initialEntries: ["/"] }),
      context: { client: {} as never, session: null },
    });
    render(<RouterProvider router={router} />);

    const vars = await varsCard();
    expect(within(vars).getByRole("button", { name: "Edit" })).toBeDisabled();
    expect(
      within(vars).queryByRole("button", { name: "Add variable" }),
    ).toBeNull();

    envKeysLoading = false;
    bump();
    await waitFor(() =>
      expect(
        within(vars).getByRole("button", { name: "Add variable" }),
      ).toBeEnabled(),
    );
    const files = await filesCard();
    expect(
      within(files).getByRole("button", { name: "Add secret file" }),
    ).toBeEnabled();

    // A background poll delivers a key added from another tab while the empty
    // auto-draft is untouched: exit edit mode to show it.
    envKeys = [{ id: "REMOTE", key: "REMOTE", managedBy: "" }];
    bump();
    await waitFor(() =>
      expect(within(vars).getByText("REMOTE")).toBeInTheDocument(),
    );
    expect(within(vars).getByRole("button", { name: "Edit" })).toBeEnabled();

    // A later poll removes that key while Variables is in read mode: re-enter
    // edit mode automatically.
    envKeys = [];
    bump();
    await waitFor(() =>
      expect(
        within(vars).getByRole("button", { name: "Add variable" }),
      ).toBeEnabled(),
    );
    expect(within(vars).queryByRole("button", { name: "Edit" })).toBeNull();
  });
});

// Each press replaces the button it was made on, and the next Tab starts from
// the control that follows, not from the top of the page. Edit goes to the
// first control it opens, the add button: a Key would load its row's value.
describe("ServiceEnvironmentEditor: where the keyboard goes (w3-routine/327)", () => {
  beforeEach(() => {
    sessionStorage.clear();
    fileNames = ["app.env", "token.txt"].map((name) => ({ id: name, name }));
  });

  it.each([
    ["Environment Variables", varsCard, "Add variable", "Delete BETA"],
    [
      "Secret Files",
      filesCard,
      "Add secret file",
      "Delete secret file token.txt",
    ],
  ])(
    "%s: Edit goes to its add button, and Cancel and a finished save back to Edit",
    async (_name, findCard, add, remove) => {
      const user = userEvent.setup();
      renderEditor({ service: null });
      const card = within(await findCard());
      const button = (name: string) => card.getByRole("button", { name });

      await press(user, button("Edit"));
      expect(button(add)).toHaveFocus();
      expect(revealEnv).not.toHaveBeenCalled();
      await press(user, button("Cancel"));
      expect(button("Edit")).toHaveFocus();

      await press(user, button("Edit"));
      await press(user, button(remove));
      expect(button("Undo")).toHaveFocus();
      await press(user, button("Undo"));
      expect(button(remove)).toHaveFocus();

      await press(user, button(remove));
      await press(user, button("Save"));
      await waitFor(() => expect(button("Edit")).toHaveFocus());
      expect(save).toHaveBeenCalledOnce();
    },
  );

  it("a new variable dropped with its row goes to the row now in its place, or to the last", async () => {
    const user = userEvent.setup();
    renderEditor();
    const card = within(await varsCard());
    await press(user, card.getByRole("button", { name: "Edit" }));
    await press(user, card.getByRole("button", { name: "Add variable" }));
    await press(user, card.getByRole("button", { name: "Delete" }));
    expect(card.getByRole("button", { name: "Delete BETA" })).toHaveFocus();
  });

  // Render's form focuses the first field of a row it adds, whatever the press
  // was made with, and of each uploaded file, so the last one keeps it. Its
  // closed menu takes the focus back to the split button after a generated
  // secret (VariablesActionButtons-85zb4W-_.js, read 2027-01-01).
  describe("Add (w3-routine/375)", () => {
    const button = (name: string) => screen.getByRole("button", { name });
    const last = (name: string) =>
      screen.getAllByRole("textbox", { name }).at(-1);

    async function edit(user: ReturnType<typeof userEvent.setup>) {
      const view = renderEditor();
      await press(user, await editVars());
      await press(user, await editFiles());
      return view.container.querySelector<HTMLInputElement>(
        'input[type="file"][multiple]',
      )!;
    }

    it.each(["keyboard", "mouse"])("by %s goes on in the row", async (by) => {
      const user = userEvent.setup();
      await edit(user);
      for (const [add, field, rows] of [
        ["Add variable", "Key", 3],
        ["Add variable", "Key", 4],
        ["Add secret file", "File name", 3],
      ] as const) {
        await (by === "mouse"
          ? user.click(button(add))
          : press(user, button(add)));
        expect(screen.getAllByRole("textbox", { name: field })).toHaveLength(
          rows,
        );
        expect(last(field)).toHaveFocus();
        expect(last(field)).toHaveValue("");
      }
    });

    it("a generated secret leaves it on the menu's button", async () => {
      const user = userEvent.setup();
      await edit(user);
      const options = button("More ways to add a variable");
      await press(user, options);
      await user.click(
        await screen.findByRole("menuitem", { name: "Generated secret" }),
      );
      expect(last("Key")).toHaveValue("NEW_SECRET");
      await waitFor(() => expect(options).toHaveFocus());
    });

    it("Upload files goes on to the last file's name, or stays when none was read", async () => {
      const user = userEvent.setup();
      const input = await edit(user);
      const file = (name: string, read: () => Promise<ArrayBuffer>) =>
        Object.defineProperty(new File([], name), "arrayBuffer", {
          value: read,
        });
      const upload = button("Upload files");
      act(() => upload.focus());

      const unread = vi.fn().mockRejectedValue(new Error("gone"));
      fireEvent.change(input, { target: { files: [file("c.txt", unread)] } });
      await act(async () => {});
      expect(unread).toHaveBeenCalled();
      expect(upload).toHaveFocus();

      const read = async () => new ArrayBuffer(0);
      fireEvent.change(input, {
        target: { files: [file("a.txt", read), file("b.txt", read)] },
      });
      await waitFor(() => expect(last("File name")).toHaveValue("b.txt"));
      expect(last("File name")).toHaveFocus();
    });

    // "Required" shows as the mouse goes down elsewhere. In place of the longer
    // rule it would move what is under it, and the mouse would come up beside
    // the button it went down on, so the rule keeps its room unseen in the same
    // cell (w3-routine/380).
    it.each([
      ["Add variable", "Key", /^Environment variable keys must/],
      ["Add secret file", "File name", /^File names must/],
    ])(
      "%s calls its field blank once the person leaves it, not when the mouse is pressed elsewhere, and keeps the rule's room",
      async (add, field, rule) => {
        const user = userEvent.setup();
        await edit(user);
        await user.click(button(add));
        await user.click(button("Upload files"));
        expect(last(field)).not.toHaveFocus();
        expect(screen.queryByRole("alert")).toBeNull();

        await user.click(button(add));
        const neutral = screen.getAllByText(rule).at(-1)!;
        expect(neutral).not.toHaveClass("invisible");
        await user.tab();
        expect(last(field)).not.toHaveFocus();
        const alert = screen.getByRole("alert");
        expect(alert).toHaveTextContent(/^Required$/);
        expect(neutral).toHaveTextContent(rule);
        expect(neutral).toHaveClass("invisible");
        expect(neutral).toHaveAttribute("aria-hidden", "true");
        expect(neutral.parentElement).toBe(alert.parentElement);
        expect(neutral.parentElement).toHaveClass("[&>*]:[grid-area:1/1]");
      },
    );
  });

  // Reveal is off while the value loads (w3-routine/331).
  describe("Reveal", () => {
    const button = (name: string) => screen.getByRole("button", { name });
    const answers = new Map<string, (value: string) => void>();
    const answer = (key: string, value: string) =>
      act(async () => answers.get(key)!(value));

    async function reveal(
      user: ReturnType<typeof userEvent.setup>,
      name: string,
    ) {
      await press(user, button(`Reveal ${name}`));
      expect(button(`Reveal ${name}`)).toBeDisabled();
      expect(document.body).toHaveFocus();
    }

    beforeEach(() => {
      answers.clear();
      const held = (name: string) =>
        new Promise<string>((resolve) => answers.set(name, resolve));
      revealEnv.mockImplementation(held);
      revealFile.mockImplementation(held);
    });

    it("keeps it once the value is there, for a variable and a secret file", async () => {
      const user = userEvent.setup();
      renderEditor();
      await varsCard();
      for (const name of ["ALPHA", "token.txt"]) {
        await reveal(user, name);
        await answer(name, "shown");
        expect(button(`Hide ${name}`)).toHaveFocus();
      }
    });

    it("leaves it on the last one pressed, or where the person went", async () => {
      const user = userEvent.setup();
      renderEditor();
      await varsCard();
      await reveal(user, "ALPHA");
      await reveal(user, "BETA");
      await answer("ALPHA", "one");
      await answer("BETA", "two");
      expect(button("Hide BETA")).toHaveFocus();

      await reveal(user, "token.txt");
      act(() => button("Copy ALPHA").focus());
      await answer("token.txt", "three");
      expect(button("Hide token.txt")).toBeEnabled();
      expect(button("Copy ALPHA")).toHaveFocus();
    });

    it("in Edit too, or puts it on Generate when the value is empty", async () => {
      const user = userEvent.setup();
      renderEditor();
      await press(user, await editVars());
      await reveal(user, "ALPHA");
      await reveal(user, "BETA");
      await answer("ALPHA", "one");
      await answer("BETA", "");
      expect(button("Generate BETA")).toHaveFocus();
      await user.keyboard("{Enter}");
      expect(button("Copy BETA")).toHaveFocus();

      await press(user, button("Hide ALPHA"));
      expect(button("Reveal ALPHA")).toHaveFocus();
    });
  });
});
