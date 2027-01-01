import { useState } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { CombinedGraphQLErrors } from "@apollo/client/errors";
import userEvent from "@testing-library/user-event";
import { loadSavedValue, replaceSavedValue } from "@/test/env-draft";
import { press } from "@/test/press";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { EnvGroupEditors } from "@/features/env-groups/components/env-group-editors";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";
import { useAdminOnlyGates } from "@/features/capabilities/hooks/use-admin-only-actions";
import {
  ADMIN_ONLY_REASON,
  ROLE_REASON,
  adminOnlyAs,
} from "@/test/mocks/admin-only";
import { codedGraphQLError } from "@/test/mocks/apollo";
import type { EnvGroupView } from "@/features/env-groups/types";
import { useOidcRecommendedProviders } from "@/features/services/hooks/use-oidc-recommendation";

const downloadTextFile = vi.hoisted(() => vi.fn());
vi.mock("@/common/lib/download-file", () => ({ downloadTextFile }));

const revealEnv = vi.fn();
const revealFile = vi.fn();
// The real useEnvGroupEnvironmentPatch runs against this mutation, so these
// tests see the exact variables a save would put on the wire (w4/m161).
const mutate = vi.fn();
const toastError = vi.fn();
const toastSuccess = vi.fn();
const toastWarning = vi.fn();

vi.mock("@apollo/client/react", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@apollo/client/react")>()),
  useMutation: () => [mutate, { loading: false }],
}));

vi.mock("sonner", () => ({
  toast: {
    success: (...args: unknown[]) => toastSuccess(...args),
    warning: (...args: unknown[]) => toastWarning(...args),
    error: (...args: unknown[]) => toastError(...args),
  },
}));

vi.mock(
  "@/features/env-groups/hooks/use-env-group-mutations",
  async (importOriginal) => {
    const actual =
      await importOriginal<
        typeof import("@/features/env-groups/hooks/use-env-group-mutations")
      >();
    return {
      ...actual,
      useRevealEnvGroupVar: () => revealEnv,
      useRevealEnvGroupSecretFile: () => revealFile,
    };
  },
);

const GROUP: EnvGroupView = {
  id: "eg-1",
  name: "shared",
  ownerId: "tea-1",
  environmentId: null,
  createdAt: null,
  updatedAt: null,
  revision: "1",
  availability: null,
  serviceLinks: [],
  envVarKeys: ["FOO"],
  secretFileNames: [],
};

// Stands in for the route: `setGroup` is how a test delivers what an
// EnvGroup poll would — the same group, re-read with a newer revision.
let setGroup: (group: EnvGroupView) => void = () => {};
const refetch = vi.fn();

function Harness({
  initial,
  autoDeploy,
}: {
  initial: EnvGroupView;
  autoDeploy: boolean;
}) {
  const [group, set] = useState(initial);
  setGroup = set;
  return (
    <EnvGroupEditors
      group={group}
      loading={false}
      error={undefined}
      refetch={refetch}
      autoDeploy={autoDeploy}
    />
  );
}

const varsCard = () =>
  screen.findByRole("region", { name: "Environment Variables" });
const filesCard = () => screen.findByRole("region", { name: "Secret Files" });
const editVars = async () =>
  within(await varsCard()).getByRole("button", { name: "Edit" });
const editFiles = async () =>
  within(await filesCard()).getByRole("button", { name: "Edit" });

/** Runs one of the save menu's choices, as a click on it does. */
async function chooseSave(
  user: ReturnType<typeof userEvent.setup>,
  name: string,
  container?: HTMLElement,
) {
  const scope = container ? within(container) : screen;
  await user.click(
    scope.getByRole("button", { name: "Environment save options" }),
  );
  await user.click(await screen.findByRole("menuitem", { name }));
}

function renderEditors(initial: EnvGroupView = GROUP, autoDeploy = false) {
  const root = createRootRoute();
  const route = createRoute({
    getParentRoute: () => root,
    path: "/",
    component: () => <Harness initial={initial} autoDeploy={autoDeploy} />,
  });
  const router = createRouter({
    routeTree: root.addChildren([route]),
    history: createMemoryHistory({ initialEntries: ["/"] }),
    context: { client: {} as never, session: null },
  });
  return render(<RouterProvider router={router} />);
}

beforeEach(() => {
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  adminOnlyAs("admin");
  revealEnv.mockReset().mockResolvedValue("secret");
  revealFile.mockReset().mockResolvedValue("file");
  mutate.mockReset();
  toastError.mockReset();
  toastSuccess.mockReset();
  toastWarning.mockReset();
  refetch.mockReset().mockResolvedValue(null);
});

// Render's group save toast (`Lt` in `VariablesActionButtons`, w4/801).
const UPDATED_VARS =
  "Updated environment variables for this environment group.";
const TRIGGERING = "Triggering a deploy for each linked resource.";

// w4/771: Render's Download .env saves a group as `<group name>.env` and its
// toast names the file.
describe("EnvGroupEditors Download .env (w4/771)", () => {
  it("saves <group name>.env and names the file in its toast", async () => {
    downloadTextFile.mockReset();
    const user = userEvent.setup();
    renderEditors();
    await user.click(await screen.findByRole("button", { name: "Export" }));
    await user.click(screen.getByRole("menuitem", { name: "Download .env" }));
    await waitFor(() =>
      expect(toastSuccess).toHaveBeenCalledWith("Downloaded shared.env"),
    );
    expect(downloadTextFile).toHaveBeenCalledWith("shared.env", "FOO=secret\n");
  });
});

describe("EnvGroupEditors — role-gated writes", () => {
  it("disables Edit for a contributor without can_create", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "CONTRIBUTOR", canCreate: false }),
    );
    renderEditors();
    expect(await screen.findByRole("button", { name: "Edit" })).toBeDisabled();
  });

  it("lets an admin enter the write draft", async () => {
    const user = userEvent.setup();
    renderEditors();
    const edit = await screen.findByRole("button", { name: "Edit" });
    expect(edit).toBeEnabled();
    await user.click(edit);
    expect(screen.getByRole("button", { name: "Add variable" })).toBeEnabled();
    expect(screen.getByRole("button", { name: "Delete FOO" })).toBeEnabled();
  });

  // w2/m95 t002: the group editor shares `EnvDraftItem` with the service
  // Environment page, so the multi-line fix must reach it through that seam —
  // this pins the sharing rather than trusting it.
  it("keeps the line breaks of a pasted multi-line value", async () => {
    const user = userEvent.setup();
    renderEditors();
    await user.click(await screen.findByRole("button", { name: "Edit" }));
    const value = screen.getByRole("textbox", { name: "Value for FOO" });
    expect(value.tagName).toBe("TEXTAREA");

    await loadSavedValue(user, value);
    await user.clear(value);
    await user.paste("first\nsecond\nthird");
    expect((value as HTMLTextAreaElement).value).toBe("first\nsecond\nthird");
  });

  // w1/207: the group's editor shows a saved value in its row too, through
  // the group's own audited reveal, once per row.
  it("shows a saved value in Edit through the group's reveal", async () => {
    const user = userEvent.setup();
    renderEditors();
    await user.click(await screen.findByRole("button", { name: "Edit" }));
    const value = screen.getByRole("textbox", { name: "Value for FOO" });
    expect(value).toHaveValue("");
    await user.click(screen.getByRole("button", { name: "Reveal FOO" }));
    await waitFor(() => expect(value).toHaveValue("secret"));
    await user.click(screen.getByRole("button", { name: "Hide FOO" }));
    await user.click(screen.getByRole("button", { name: "Reveal FOO" }));
    expect(value).toHaveValue("secret");
    expect(revealEnv).toHaveBeenCalledExactlyOnceWith("FOO");
  });

  // w1/255: Copy and a saved file's name load through the group's reveals,
  // each from its own card's Edit (w35/m1085).
  it("copies a value and loads a file through the group's reveals", async () => {
    const user = userEvent.setup();
    renderEditors({ ...GROUP, secretFileNames: ["cert.pem"] });
    await user.click(await editVars());
    const writeText = vi.spyOn(navigator.clipboard, "writeText");
    await user.click(screen.getByRole("button", { name: "Copy FOO" }));
    await waitFor(() => expect(writeText).toHaveBeenCalledWith("secret"));
    expect(revealEnv).toHaveBeenCalledExactlyOnceWith("FOO");

    await user.click(await editFiles());
    await user.click(screen.getByRole("textbox", { name: "File name" }));
    await waitFor(() =>
      expect(revealFile).toHaveBeenCalledExactlyOnceWith("cert.pem"),
    );
  });

  // w4/772: the group editor adds an imported or pasted key it holds as a row
  // of its own, as Render's does, and marks the repeat until one is removed.
  it("imports a key the group holds as a second row, marked on the repeat", async () => {
    const user = userEvent.setup();
    renderEditors();
    await user.click(await screen.findByRole("button", { name: "Edit" }));
    await user.click(
      screen.getByRole("button", { name: "More ways to add a variable" }),
    );
    await user.click(
      await screen.findByRole("menuitem", { name: "Import from .env" }),
    );
    await user.click(screen.getByRole("textbox", { name: "Dotenv contents" }));
    await user.paste("FOO=2");
    await user.click(screen.getByRole("button", { name: "Add variables" }));

    const keys = screen.getAllByRole("textbox", { name: "Key" });
    expect(keys.map((key) => (key as HTMLInputElement).value)).toEqual([
      "FOO",
      "FOO",
    ]);
    expect(screen.getByRole("alert")).toHaveTextContent(
      'Duplicate key "FOO" is not allowed.',
    );
    expect(keys[0]).toHaveAttribute("aria-invalid", "false");
    expect(keys[1]).toHaveAttribute("aria-invalid", "true");
    expect(screen.getByRole("button", { name: /^Save/ })).toBeDisabled();

    await user.click(screen.getAllByRole("button", { name: "Delete FOO" })[0]);
    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.getByRole("button", { name: /^Save/ })).toBeEnabled();
  });

  it("turns a .env pasted into a File name into one secret file per variable", async () => {
    const user = userEvent.setup();
    renderEditors();
    await user.click(
      await screen.findByRole("button", { name: "Add secret file" }),
    );
    await user.click(screen.getByRole("textbox", { name: "File name" }));
    await user.paste("a.txt=1\nb.txt=2");
    expect(
      screen
        .getAllByRole("textbox", { name: "File name" })
        .map((name) => (name as HTMLInputElement).value),
    ).toEqual(["a.txt", "b.txt"]);
  });
});

// w4/139's pass-5 retest reproduced the same coupled rows on an environment
// GROUP, which is the editor's second production caller. The fix lives in the
// shared editor, so this asserts the group wrapper reaches it — including that
// the group's persisted row (FOO) is untouched, as the live retest observed.
describe("EnvGroupEditors restored-draft row identity (w4/139)", () => {
  beforeEach(() => {
    sessionStorage.clear();
  });

  it("keeps a restored variable independent of one added afterwards", async () => {
    const user = userEvent.setup();
    const first = renderEditors();

    await user.click(await screen.findByRole("button", { name: "Edit" }));
    await user.click(screen.getByRole("button", { name: "Add variable" }));
    const initialKeys = screen.getAllByRole("textbox", { name: "Key" });
    await user.type(initialKeys[initialKeys.length - 1]!, "QA_FIRST");

    first.unmount();
    renderEditors();
    expect(await screen.findByText("Restored unsaved changes")).toBeVisible();

    await user.click(screen.getByRole("button", { name: "Add variable" }));
    const keys = screen.getAllByRole("textbox", { name: "Key" });
    await user.type(keys[keys.length - 1]!, "QA_SECOND");

    const values = keys.map((input) => (input as HTMLInputElement).value);
    expect(values).toContain("QA_FIRST");
    expect(values).toContain("QA_SECOND");
    // The group's saved row stays as it was — the live retest's control.
    expect(
      screen.getByRole("textbox", { name: "Value for FOO" }),
    ).toBeInTheDocument();
  });
});

// w21/047: the group editor is the service editor's component, so the server's
// value rules mark its rows too.
// w1/m700: Render's environment group editor offers all three of a service's
// save choices and runs the first when a linked service that is not suspended
// deploys on a change, "Save only" otherwise (EditableEnvGroup, `St`).
describe("EnvGroupEditors save choices (w1/m700)", () => {
  const saved = {
    data: {
      patchEnvGroupEnvironment: {
        envVarKeys: ["FOO"],
        secretFileNames: [],
        revision: "egr1_next",
        affectedServiceIds: [],
        failedServiceIds: [],
        pendingServiceIds: [],
        rolledOut: true,
      },
    },
  };

  beforeEach(() => {
    sessionStorage.clear();
  });

  it.each([
    [true, "Save, rebuild, and deploy", "rebuild"],
    [false, "Save only", "save_only"],
  ])(
    "with a linked service deploying on a change %s, runs %s",
    async (autoDeploy, main, saveMode) => {
      mutate.mockResolvedValueOnce(saved);
      const user = userEvent.setup();
      renderEditors({ ...GROUP, revision: "egr1_A" }, autoDeploy);
      await user.click(await screen.findByRole("button", { name: "Edit" }));
      await replaceSavedValue(
        user,
        screen.getByRole("textbox", { name: "Value for FOO" }),
        "changed",
      );
      await user.click(
        screen.getByRole("button", { name: "Environment save options" }),
      );
      expect(
        screen.getAllByRole("menuitem").map((item) => item.textContent),
      ).toEqual(["Save, rebuild, and deploy", "Save and deploy", "Save only"]);
      await user.keyboard("{Escape}");
      await user.click(screen.getByRole("button", { name: main }));
      await waitFor(() => expect(mutate).toHaveBeenCalledTimes(1));
      expect(mutate.mock.calls[0]![0].variables.saveMode).toBe(saveMode);
    },
  );
});

describe("EnvGroupEditors value rules (w21/047)", () => {
  it("marks a PORT the operator would ignore in its row and holds Save", async () => {
    const user = userEvent.setup();
    renderEditors();
    await user.click(await screen.findByRole("button", { name: "Edit" }));
    await user.click(screen.getByRole("button", { name: "Add variable" }));
    const keys = screen.getAllByRole("textbox", { name: "Key" });
    await user.type(keys[keys.length - 1]!, "PORT");
    const value = screen.getByRole("textbox", { name: "Value for PORT" });
    await user.click(value);
    await user.paste("abc");

    expect(value).toHaveAttribute("aria-invalid", "true");
    expect(value).toHaveAccessibleDescription(
      /PORT must be a whole number from 1 to 65535/,
    );
    expect(screen.getByRole("button", { name: "Save only" })).toBeDisabled();
  });
});

// w4/m161: two tabs edit one group. B saves first; A's 30-second poll then
// delivers B's revision. A's draft must keep the revision it was opened from,
// so A's save is refused instead of silently overwriting B's value.
describe("EnvGroupEditors draft base revision (w4/m161)", () => {
  const conflict = () =>
    new CombinedGraphQLErrors({
      errors: [
        {
          message:
            "the environment group changed; refresh it before saving again",
          extensions: { code: "ENV_GROUP_REVISION_CONFLICT" },
        },
      ],
    });
  const accepted = (revision: string) => ({
    data: {
      patchEnvGroupEnvironment: {
        envVarKeys: ["FOO"],
        secretFileNames: [],
        revision,
        affectedServiceIds: [],
        failedServiceIds: [],
        rolledOut: true,
      },
    },
  });
  const sentRevisions = () =>
    mutate.mock.calls.map(([call]) => call.variables.expectedRevision);
  const STALE_DRAFT =
    "This environment group may have changed since your draft began, so the draft wasn't saved. Copy anything you need, discard the draft, and edit again to start from the latest version.";

  async function saveOnly(user: ReturnType<typeof userEvent.setup>) {
    await user.click(
      screen.getByRole("button", { name: "Environment save options" }),
    );
    await user.click(
      await screen.findByRole("menuitem", { name: "Save only" }),
    );
  }

  function poll(revision: string) {
    act(() => setGroup({ ...GROUP, revision }));
  }

  beforeEach(() => {
    sessionStorage.clear();
  });

  it("saves against the revision Edit captured, not a later poll's, and keeps the refused draft", async () => {
    mutate.mockRejectedValueOnce(conflict());
    const user = userEvent.setup();
    renderEditors({ ...GROUP, revision: "egr1_A" });

    await user.click(await screen.findByRole("button", { name: "Edit" }));
    const value = screen.getByRole("textbox", { name: "Value for FOO" });
    await replaceSavedValue(user, value, "tab-a");

    poll("egr1_B"); // tab B saved; tab A's poll reads it
    // The poll neither drops the draft nor steals its focus.
    expect(value).toHaveValue("tab-a");
    expect(value).toHaveFocus();

    await saveOnly(user);
    await waitFor(() => expect(mutate).toHaveBeenCalledTimes(1));
    expect(mutate).toHaveBeenCalledWith({
      variables: {
        id: "eg-1",
        envVars: [{ key: "FOO", value: "tab-a" }],
        secretFiles: [],
        saveMode: "save_only",
        expectedRevision: "egr1_A",
      },
    });
    // Refused honestly: no automatic retry with the polled token, the typed
    // draft is still there to copy, and no refresh pretends it saved.
    expect(toastError).toHaveBeenCalledWith(STALE_DRAFT);
    expect(screen.getByRole("textbox", { name: "Value for FOO" })).toHaveValue(
      "tab-a",
    );
    expect(refetch).not.toHaveBeenCalled();

    // A second attempt still carries the original base — no silent rebase.
    mutate.mockRejectedValueOnce(conflict());
    await saveOnly(user);
    await waitFor(() => expect(mutate).toHaveBeenCalledTimes(2));
    expect(sentRevisions()).toEqual(["egr1_A", "egr1_A"]);

    // Explicit discard, then a fresh edit starts from the latest read.
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    await user.click(screen.getByRole("button", { name: "Edit" }));
    await replaceSavedValue(
      user,
      screen.getByRole("textbox", { name: "Value for FOO" }),
      "fresh",
    );
    mutate.mockResolvedValueOnce(accepted("egr1_C"));
    await saveOnly(user);
    await waitFor(() => expect(mutate).toHaveBeenCalledTimes(3));
    expect(sentRevisions()).toEqual(["egr1_A", "egr1_A", "egr1_B"]);
    expect(await screen.findByRole("button", { name: "Edit" })).toBeEnabled();
    expect(refetch).toHaveBeenCalledTimes(1);
  });

  it("pins the base when Edit opens a still-clean draft", async () => {
    mutate.mockResolvedValueOnce(accepted("egr1_C"));
    const user = userEvent.setup();
    renderEditors({ ...GROUP, revision: "egr1_A" });

    await user.click(await screen.findByRole("button", { name: "Edit" }));
    poll("egr1_B");
    await replaceSavedValue(
      user,
      screen.getByRole("textbox", { name: "Value for FOO" }),
      "late",
    );
    await saveOnly(user);
    await waitFor(() => expect(sentRevisions()).toEqual(["egr1_A"]));
  });

  it("pins the base for a file-only draft", async () => {
    mutate.mockRejectedValueOnce(conflict());
    const user = userEvent.setup();
    renderEditors({
      ...GROUP,
      revision: "egr1_A",
      envVarKeys: [],
      secretFileNames: ["cert.pem"],
    });

    await user.click(await editFiles());
    await user.click(
      screen.getByRole("button", { name: "Delete secret file cert.pem" }),
    );
    poll("egr1_B");
    await saveOnly(user);
    await waitFor(() =>
      expect(mutate).toHaveBeenCalledWith({
        variables: {
          id: "eg-1",
          envVars: [],
          secretFiles: [{ name: "cert.pem", delete: true }],
          saveMode: "save_only",
          expectedRevision: "egr1_A",
        },
      }),
    );
    expect(toastError).toHaveBeenCalledWith(STALE_DRAFT);
  });

  it("closes an accepted draft even when the follow-up refresh fails", async () => {
    mutate.mockResolvedValueOnce(accepted("egr1_C"));
    refetch.mockRejectedValueOnce(new Error("network"));
    const user = userEvent.setup();
    renderEditors({ ...GROUP, revision: "egr1_A" });

    await user.click(await screen.findByRole("button", { name: "Edit" }));
    await replaceSavedValue(
      user,
      screen.getByRole("textbox", { name: "Value for FOO" }),
      "kept",
    );
    await saveOnly(user);
    expect(await screen.findByRole("button", { name: "Edit" })).toBeEnabled();
    expect(mutate).toHaveBeenCalledTimes(1);
    expect(toastError).not.toHaveBeenCalled();
  });

  it("keeps Edit unavailable until the group's revision has been read", async () => {
    renderEditors({ ...GROUP, revision: null });
    expect(await screen.findByRole("button", { name: "Edit" })).toBeDisabled();
  });

  it("restores a draft after reauthentication with its original base", async () => {
    mutate.mockRejectedValueOnce(conflict());
    const user = userEvent.setup();
    const first = renderEditors({ ...GROUP, revision: "egr1_A" });
    await user.click(await screen.findByRole("button", { name: "Edit" }));
    await replaceSavedValue(
      user,
      screen.getByRole("textbox", { name: "Value for FOO" }),
      "before-login",
    );

    first.unmount();
    renderEditors({ ...GROUP, revision: "egr1_B" });
    expect(await screen.findByText("Restored unsaved changes")).toBeVisible();
    await saveOnly(user);
    await waitFor(() => expect(sentRevisions()).toEqual(["egr1_A"]));
    expect(screen.getByRole("textbox", { name: "Value for FOO" })).toHaveValue(
      "before-login",
    );
  });

  it("refuses to save a restored draft stored before drafts carried a base", async () => {
    // The pre-w4/m161 stored shape: rows only, no baseRevision.
    sessionStorage.setItem(
      "bex:reauth-draft:env:eg-1",
      JSON.stringify({
        account: "usr-test",
        value: {
          at: Date.now(),
          value: {
            envVars: [
              {
                id: "env:FOO",
                originalKey: "FOO",
                key: "FOO",
                value: "legacy",
                valueChanged: true,
                deleted: false,
              },
            ],
            secretFiles: [],
          },
        },
      }),
    );
    const user = userEvent.setup();
    renderEditors({ ...GROUP, revision: "egr1_B" });
    expect(await screen.findByText("Restored unsaved changes")).toBeVisible();

    await saveOnly(user);
    expect(toastError).toHaveBeenCalledWith(STALE_DRAFT);
    expect(mutate).not.toHaveBeenCalled();
    // Still visible to copy from.
    expect(screen.getByRole("textbox", { name: "Value for FOO" })).toHaveValue(
      "legacy",
    );

    await user.click(
      screen.getByRole("button", { name: "Discard restored changes" }),
    );
    await user.click(screen.getByRole("button", { name: "Edit" }));
    await replaceSavedValue(
      user,
      screen.getByRole("textbox", { name: "Value for FOO" }),
      "fresh",
    );
    mutate.mockResolvedValueOnce(accepted("egr1_C"));
    await saveOnly(user);
    await waitFor(() => expect(sentRevisions()).toEqual(["egr1_B"]));
  });
});

// w4/805: Render's group save (`Lt`) adds "Triggering a deploy for each linked
// resource." to either deploying choice once the save stood, whatever the
// server started. bex-api still names the linked services it left for their
// next deploy (Auto-Deploy off, suspended, a build source) in
// pendingServiceIds, but the toast reads as Render's: w4/224 had it say the
// title alone when no deploy started.
describe("EnvGroupEditors deploying save that started no deploy (w4/805)", () => {
  const result = (
    affected: string[] | null,
    pending: string[] | null,
    failed: string[] | null = [],
  ) => ({
    data: {
      patchEnvGroupEnvironment: {
        envVarKeys: ["FOO"],
        secretFileNames: [],
        revision: "egr1_next",
        affectedServiceIds: affected,
        failedServiceIds: failed,
        pendingServiceIds: pending,
        rolledOut: true,
      },
    },
  });

  beforeEach(() => {
    sessionStorage.clear();
  });

  describe.each(["Save, rebuild, and deploy", "Save and deploy"])(
    "%s",
    (choice) => {
      it.each<[string, string[] | null, string[] | null, string[] | null]>([
        [
          "every linked service waits for its next deploy",
          ["off"],
          ["off"],
          [],
        ],
        [
          "one linked service deploys and one waits",
          ["on", "off"],
          ["off"],
          [],
        ],
        ["the group has no linked service", [], [], []],
        ["the answer's lists are null", null, null, null],
      ])(
        "names the deploy when %s",
        async (_case, affected, pending, failed) => {
          mutate.mockResolvedValueOnce(result(affected, pending, failed));
          const user = userEvent.setup();
          renderEditors({ ...GROUP, revision: "egr1_A" });
          await user.click(await screen.findByRole("button", { name: "Edit" }));
          await replaceSavedValue(
            user,
            screen.getByRole("textbox", { name: "Value for FOO" }),
            "changed",
          );
          await chooseSave(user, choice);
          await waitFor(() =>
            expect(toastSuccess).toHaveBeenCalledWith(UPDATED_VARS, {
              description: TRIGGERING,
            }),
          );
          expect(toastWarning).not.toHaveBeenCalled();
        },
      );
    },
  );
});

// w4/801: Render's group save (`Lt`) toasts "Updated <environment
// variables|secret files> for this environment group.", then "Triggering a
// deploy for each linked resource." for either deploying choice. A save whose
// deploy was refused leaves Edit and warns, until dismissed, "We weren't able
// to trigger one or more deploys. <reason>". Render offers no retry.
describe("EnvGroupEditors in Render's save toast (w4/801)", () => {
  const NOT_TRIGGERED = "We weren't able to trigger one or more deploys.";
  const answer = (over: Record<string, unknown> = {}) => ({
    data: {
      patchEnvGroupEnvironment: {
        envVarKeys: ["FOO"],
        secretFileNames: [],
        revision: "egr1_next",
        affectedServiceIds: ["web"],
        failedServiceIds: [],
        pendingServiceIds: [],
        rolledOut: true,
        rolloutError: null,
        ...over,
      },
    },
  });

  async function saveChanged(choice: string) {
    const user = userEvent.setup();
    renderEditors({ ...GROUP, revision: "egr1_A" });
    await user.click(await screen.findByRole("button", { name: "Edit" }));
    await replaceSavedValue(
      user,
      screen.getByRole("textbox", { name: "Value for FOO" }),
      "changed",
    );
    await chooseSave(user, choice);
    await waitFor(() => expect(mutate).toHaveBeenCalledTimes(1));
  }

  beforeEach(() => {
    sessionStorage.clear();
  });

  it.each(["Save, rebuild, and deploy", "Save and deploy"])(
    "%s says it is triggering a deploy for each linked resource",
    async (choice) => {
      mutate.mockResolvedValueOnce(answer());
      await saveChanged(choice);
      await waitFor(() =>
        expect(toastSuccess).toHaveBeenCalledWith(UPDATED_VARS, {
          description: TRIGGERING,
        }),
      );
      expect(toastWarning).not.toHaveBeenCalled();
    },
  );

  it("Save only names no deploy", async () => {
    mutate.mockResolvedValueOnce(answer());
    await saveChanged("Save only");
    await waitFor(() =>
      expect(toastSuccess).toHaveBeenCalledWith(UPDATED_VARS, {
        description: undefined,
      }),
    );
  });

  it("says secret files when saving the Secret Files card", async () => {
    mutate.mockResolvedValueOnce(answer({ envVarKeys: [] }));
    const user = userEvent.setup();
    renderEditors({
      ...GROUP,
      revision: "egr1_A",
      envVarKeys: [],
      secretFileNames: ["cert.pem"],
    });
    await user.click(await editFiles());
    await user.click(
      screen.getByRole("button", { name: "Delete secret file cert.pem" }),
    );
    await chooseSave(user, "Save and deploy");
    await waitFor(() =>
      expect(toastSuccess).toHaveBeenCalledWith(
        "Updated secret files for this environment group.",
        { description: TRIGGERING },
      ),
    );
  });

  it.each(["Save, rebuild, and deploy", "Save and deploy"])(
    "%s warns until dismissed with bex-api's reason when a deploy was refused, with no retry",
    async (choice) => {
      mutate.mockResolvedValueOnce(
        answer({
          failedServiceIds: ["web"],
          rolledOut: false,
          rolloutError: "a deploy is already in progress.",
        }),
      );
      await saveChanged(choice);
      await waitFor(() =>
        expect(toastWarning).toHaveBeenCalledWith(UPDATED_VARS, {
          description: `${NOT_TRIGGERED} A deploy is already in progress.`,
          duration: Infinity,
          closeButton: true,
        }),
      );
      expect(toastSuccess).not.toHaveBeenCalled();
      // The save stood: Edit is over, and nothing offers to start it again.
      expect(await screen.findByRole("button", { name: "Edit" })).toBeEnabled();
      expect(screen.queryByRole("button", { name: /retry/i })).toBeNull();
      expect(mutate).toHaveBeenCalledTimes(1);
    },
  );

  it("reads the sentence alone when bex-api gave no reason", async () => {
    mutate.mockResolvedValueOnce(
      answer({ failedServiceIds: ["web"], rolledOut: false }),
    );
    await saveChanged("Save and deploy");
    await waitFor(() =>
      expect(toastWarning).toHaveBeenCalledWith(UPDATED_VARS, {
        description: NOT_TRIGGERED,
        duration: Infinity,
        closeButton: true,
      }),
    );
  });
});

// w4/m205 through the group adapter (the surface the finding reproduced on).
describe("EnvGroupEditors overlapping file uploads (w4/m205)", () => {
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

  // w4/776: as Render's Upload files does, a name the draft already holds is
  // added as a row of its own and marked, where w4/628 skipped it.
  it("adds an overlapping same-name selection as a row and marks the repeat until one is removed", async () => {
    const user = userEvent.setup();
    const { container } = renderEditors();
    await user.click(
      await screen.findByRole("button", { name: "Add secret file" }),
    );
    const batch = Array.from({ length: 8 }, (_, index) =>
      heldFile(`qa-${index}.txt`, `batch-${index}`),
    );
    const repeat = heldFile("qa-0.txt", "second-selection");
    select(container, ...batch.map((held) => held.file));
    select(container, repeat.file);
    await repeat.land();
    for (const held of batch) await held.land();

    await waitFor(() =>
      expect(screen.getAllByDisplayValue(/^qa-\d\.txt$/)).toHaveLength(9),
    );
    const names = screen.getAllByDisplayValue("qa-0.txt");
    expect(names).toHaveLength(2);
    // The selection that landed first holds the name; the batch's copy is
    // the repeat.
    expect(names.map((name) => name.getAttribute("aria-invalid"))).toEqual([
      "false",
      "true",
    ]);
    expect(screen.getByRole("alert")).toHaveTextContent(
      'Duplicate key "qa-0.txt" is not allowed.',
    );
    const save = screen.getByRole("button", { name: /^Save/ });
    expect(save).toBeDisabled();

    await user.click(
      screen.getAllByRole("button", {
        name: "Delete secret file qa-0.txt",
      })[1],
    );
    expect(screen.queryByText(/Duplicate key/)).not.toBeInTheDocument();
    expect(screen.getAllByDisplayValue("qa-0.txt")).toHaveLength(1);
    expect(save).toBeEnabled();
  });

  it("drops a read that finishes after the page moved to another group", async () => {
    const user = userEvent.setup();
    const { container } = renderEditors();
    await user.click(
      await screen.findByRole("button", { name: "Add secret file" }),
    );
    const late = heldFile("late.txt", "late");
    select(container, late.file);
    act(() => setGroup({ ...GROUP, id: "evg-other", name: "other" }));
    await late.land();
    expect(screen.queryByDisplayValue("late.txt")).not.toBeInTheDocument();
  });
});

it("on a group's page, Add goes on in the row it adds (w3-routine/375)", async () => {
  const user = userEvent.setup();
  renderEditors();
  await press(user, await editVars());
  await press(user, screen.getByRole("button", { name: "Add variable" }));
  expect(screen.getAllByRole("textbox", { name: "Key" })[1]).toHaveFocus();
  await press(user, screen.getByRole("button", { name: "Add secret file" }));
  expect(screen.getByRole("textbox", { name: "File name" })).toHaveFocus();
});

// w4/286 through the group adapter, which asks the server for the value.
describe("EnvGroupEditors generated secret names (w4/286)", () => {
  it("names a generated secret past a padded existing key", async () => {
    const user = userEvent.setup();
    renderEditors({ ...GROUP, envVarKeys: ["NEW_SECRET"] });
    await user.click(await screen.findByRole("button", { name: "Edit" }));
    const existing = screen.getByDisplayValue("NEW_SECRET");
    await user.clear(existing);
    await user.type(existing, " NEW_SECRET ");
    await user.click(
      screen.getByRole("button", { name: "More ways to add a variable" }),
    );
    await user.click(
      await screen.findByRole("menuitem", { name: "Generated secret" }),
    );
    expect(screen.getByDisplayValue("NEW_SECRET_2")).toBeInTheDocument();
    expect(screen.queryByText(/Duplicate key/)).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: /^Save/ })).toBeEnabled();
  });
});

// w4/m594: Render keeps viewing and changing a protected environment's group
// variables and secret files to Admins. A Developer was offered every write
// and every reveal, and read a 403 after the click.
describe("EnvGroupEditors — a protected group's values", () => {
  it("disables every write and reveal for a Developer with Render's reason, and sends nothing", async () => {
    adminOnlyAs("developer");
    const user = userEvent.setup();
    renderEditors({ ...GROUP, environmentId: "evm-prod" });
    // The router renders the editors after a tick: ask once they are drawn.
    const edit = await screen.findByRole("button", { name: "Edit" });
    expect(useAdminOnlyGates).toHaveBeenCalledWith("envGroup", "eg-1");
    expect(edit).toBeDisabled();
    await user.hover(edit.parentElement!);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      ADMIN_ONLY_REASON,
    );
    const reveal = screen.getByRole("button", { name: "Reveal FOO" });
    expect(reveal).toBeDisabled();
    await user.click(reveal);
    await user.click(edit);
    expect(revealEnv).not.toHaveBeenCalled();
    expect(mutate).not.toHaveBeenCalled();
  });

  it("gives a Viewer the role reason", async () => {
    adminOnlyAs("viewer");
    const user = userEvent.setup();
    renderEditors();
    const reveal = await screen.findByRole("button", { name: "Reveal FOO" });
    expect(reveal).toBeDisabled();
    await user.hover(reveal.parentElement!);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(ROLE_REASON);
  });

  it("keeps them for an Admin", async () => {
    const user = userEvent.setup();
    renderEditors();
    await user.click(await screen.findByRole("button", { name: "Reveal FOO" }));
    expect(revealEnv).toHaveBeenCalledWith("FOO");
    expect(screen.getByRole("button", { name: "Edit" })).toBeEnabled();
  });

  // bex-api leaves the names out of a group whose values the member may not
  // read, as Render's API does; two empty lists would read as an empty group.
  it.each([
    ["a Developer in a protected environment", "developer", ADMIN_ONLY_REASON],
    ["a Viewer", "viewer", ROLE_REASON],
  ] as const)(
    "says the variables and secret files are hidden from %s, and why",
    async (_who, caller, reason) => {
      adminOnlyAs(caller);
      renderEditors({ ...GROUP, revision: "", envVarKeys: [] });

      const vars = await varsCard();
      expect(vars).toHaveTextContent("Environment variables are hidden");
      expect(vars).toHaveTextContent(reason);
      expect(vars).not.toHaveTextContent("No environment variables");
      const files = await filesCard();
      expect(files).toHaveTextContent("Secret files are hidden");
      expect(files).toHaveTextContent(reason);
      expect(files).not.toHaveTextContent("No secret files");
      expect(await editVars()).toBeDisabled();
      expect(
        within(files).queryByRole("button", { name: "Add secret file" }),
      ).toBeNull();
    },
  );

  it("draws the names again once an answer carries them", async () => {
    adminOnlyAs("developer");
    renderEditors({ ...GROUP, revision: "", envVarKeys: [] });
    expect(await varsCard()).toHaveTextContent(
      "Environment variables are hidden",
    );

    adminOnlyAs("admin");
    act(() => setGroup(GROUP));
    const vars = await varsCard();
    expect(vars).not.toHaveTextContent("hidden");
    expect(within(vars).getByText("FOO")).toBeInTheDocument();
    expect(await editVars()).toBeEnabled();
  });

  it("reads a raced refusal of a reveal as the same reason", async () => {
    revealEnv.mockRejectedValue(
      codedGraphQLError("PROTECTED_ENVIRONMENT_ADMIN_REQUIRED"),
    );
    const user = userEvent.setup();
    renderEditors();
    await user.click(await screen.findByRole("button", { name: "Reveal FOO" }));
    await waitFor(() =>
      expect(toastError).toHaveBeenCalledWith(ADMIN_ONLY_REASON),
    );
  });
});

// Render's Managed OIDC recommendation shows on an environment group's page
// too, for the providers bex-api enables (w1/m701).
describe("EnvGroupEditors OIDC recommendation (w1/m701)", () => {
  it("recommends OIDC for a group holding a long-lived key", async () => {
    vi.mocked(useOidcRecommendedProviders).mockReturnValue({
      providers: ["anthropic", "openai"],
      loading: false,
    });
    renderEditors({
      ...GROUP,
      envVarKeys: ["ANTHROPIC_API_KEY", "OPENAI_API_KEY", "FOO"],
    });
    expect(
      await screen.findByText(/long-lived Anthropic and OpenAI API keys\./),
    ).toBeInTheDocument();
    expect(screen.getAllByRole("link").map((link) => link.textContent)).toEqual(
      ["Set up Anthropic", "Set up OpenAI"],
    );
    expect(vi.mocked(useOidcRecommendedProviders)).toHaveBeenCalledWith(false);
  });
});

// w35/m1085: on an environment group page, Variables and Secret Files each
// have their own Edit, draft, Save and toast, and saving one leaves the
// other's saved state (and any open draft) untouched.
describe("EnvGroupEditors independent cards (w35/m1085)", () => {
  const accepted = (revision: string) => ({
    data: {
      patchEnvGroupEnvironment: {
        envVarKeys: ["FOO"],
        secretFileNames: ["cert.pem"],
        revision,
        affectedServiceIds: [],
        failedServiceIds: [],
        pendingServiceIds: [],
        rolledOut: true,
        rolloutError: null,
      },
    },
  });

  beforeEach(() => {
    sessionStorage.clear();
  });

  it("edits each card independently without opening the other", async () => {
    const user = userEvent.setup();
    renderEditors({
      ...GROUP,
      revision: "egr1_A",
      envVarKeys: ["FOO"],
      secretFileNames: ["cert.pem"],
    });

    await user.click(await editFiles());
    // Secret Files is editing; Variables stays in read mode.
    expect(screen.getByDisplayValue("cert.pem")).toBeInTheDocument();
    expect(screen.queryByRole("textbox", { name: "Key" })).toBeNull();
    expect(await editVars()).toBeEnabled();

    await user.click(
      within(await filesCard()).getByRole("button", { name: "Cancel" }),
    );
    expect(await editFiles()).toBeEnabled();

    await user.click(await editVars());
    // Variables is editing; Secret Files stays in read mode.
    expect(
      screen.getByRole("textbox", { name: "Value for FOO" }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("textbox", { name: "File name" })).toBeNull();
    expect(await editFiles()).toBeEnabled();
  });

  it("saves one card with a pending draft on the other and hands the committed revision forward", async () => {
    mutate
      .mockResolvedValueOnce(accepted("egr1_B"))
      .mockResolvedValueOnce(accepted("egr1_C"));
    const user = userEvent.setup();
    renderEditors(
      {
        ...GROUP,
        revision: "egr1_A",
        envVarKeys: ["FOO"],
        secretFileNames: ["cert.pem"],
      },
      true,
    );

    await user.click(await editVars());
    await user.click(await editFiles());

    await replaceSavedValue(
      user,
      screen.getByRole("textbox", { name: "Value for FOO" }),
      "next-foo",
    );
    const fileInput = screen.getByDisplayValue("cert.pem");
    await user.clear(fileInput);
    await user.type(fileInput, "tls.pem");

    // Save Variables only.
    await chooseSave(user, "Save only", await varsCard());
    await waitFor(() => expect(mutate).toHaveBeenCalledTimes(1));
    expect(mutate).toHaveBeenNthCalledWith(1, {
      variables: {
        id: "eg-1",
        envVars: [{ key: "FOO", value: "next-foo" }],
        secretFiles: [],
        saveMode: "save_only",
        expectedRevision: "egr1_A",
      },
    });
    expect(toastSuccess).toHaveBeenCalledWith(UPDATED_VARS, {
      description: undefined,
    });
    // Variables left Edit; Secret Files kept its pending rename.
    expect(await editVars()).toBeEnabled();
    expect(screen.getByDisplayValue("tls.pem")).toBeInTheDocument();

    // Saving Secret Files next uses the revision Variables committed (egr1_B),
    // writes only secretFiles, and names Secret Files in its toast.
    await chooseSave(user, "Save and deploy", await filesCard());
    await waitFor(() => expect(mutate).toHaveBeenCalledTimes(2));
    expect(mutate).toHaveBeenNthCalledWith(2, {
      variables: {
        id: "eg-1",
        envVars: [],
        secretFiles: [{ name: "tls.pem", fromName: "cert.pem" }],
        saveMode: "deploy",
        expectedRevision: "egr1_B",
      },
    });
    expect(toastSuccess).toHaveBeenCalledWith(
      "Updated secret files for this environment group.",
      { description: TRIGGERING },
    );
    expect(await editFiles()).toBeEnabled();
  });

  // w35/003: environment group variable and secret-file lists sort naturally
  // with Render's numeric collator (KEY_2 before KEY_10, DB_URL before DBX).
  it("lists variables and secret files in natural order in read and edit views", async () => {
    const user = userEvent.setup();
    renderEditors({
      ...GROUP,
      envVarKeys: ["DBX", "DB_URL", "KEY_10", "KEY_2"],
      secretFileNames: ["DBX.pem", "DB_URL.pem", "KEY_10.pem", "KEY_2.pem"],
    });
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

// w35/006: on an environment group page, editable empty cards start directly
// in edit mode and stay in edit mode when Cancel or Save leaves 0 rows, while
// preserving CAS revision semantics across polls and sequential saves.
describe("EnvGroupEditors empty cards start in edit mode (w35/006)", () => {
  const accepted = (
    revision: string,
    envVarKeys: string[] = [],
    secretFileNames: string[] = [],
  ) => ({
    data: {
      patchEnvGroupEnvironment: {
        envVarKeys,
        secretFileNames,
        revision,
        affectedServiceIds: [],
        failedServiceIds: [],
        pendingServiceIds: [],
        rolledOut: true,
        rolloutError: null,
      },
    },
  });

  beforeEach(() => {
    sessionStorage.clear();
  });

  it("starts empty cards in edit mode, keeps edit mode on Cancel and after deleting the last row, and carries the committed revision", async () => {
    const user = userEvent.setup();
    renderEditors({
      ...GROUP,
      revision: "egr1_A",
      envVarKeys: [],
      secretFileNames: [],
    });

    const vars = await varsCard();
    const files = await filesCard();

    expect(within(vars).queryByRole("button", { name: "Edit" })).toBeNull();
    expect(within(vars).queryByRole("button", { name: "Cancel" })).toBeNull();
    expect(
      within(vars).getByRole("button", { name: "Add variable" }),
    ).toBeEnabled();
    expect(within(files).queryByRole("button", { name: "Edit" })).toBeNull();
    expect(within(files).queryByRole("button", { name: "Cancel" })).toBeNull();
    expect(
      within(files).getByRole("button", { name: "Add secret file" }),
    ).toBeEnabled();
    expect(
      within(files).getByRole("button", { name: "Upload files" }),
    ).toBeEnabled();

    // Adding a variable then clicking Cancel clears it and stays in edit mode.
    await user.click(
      within(vars).getByRole("button", { name: "Add variable" }),
    );
    await user.type(within(vars).getByRole("textbox", { name: "Key" }), "TMP");
    await user.click(within(vars).getByRole("button", { name: "Cancel" }));
    expect(within(vars).queryByRole("textbox", { name: "Key" })).toBeNull();
    expect(within(vars).queryByRole("button", { name: "Cancel" })).toBeNull();
    expect(
      within(vars).getByRole("button", { name: "Add variable" }),
    ).toBeEnabled();

    // A poll advances the revision while the empty auto-draft is untouched;
    // adding a row afterwards captures that latest revision.
    act(() =>
      setGroup({
        ...GROUP,
        revision: "egr1_B",
        envVarKeys: [],
        secretFileNames: [],
      }),
    );
    await user.click(
      within(vars).getByRole("button", { name: "Add variable" }),
    );
    await user.type(
      within(vars).getByRole("textbox", { name: "Key" }),
      "FIRST",
    );
    await user.type(
      within(vars).getByRole("textbox", { name: "Value for FIRST" }),
      "one",
    );
    mutate.mockResolvedValueOnce(accepted("egr1_C", ["FIRST"], []));
    await chooseSave(user, "Save only", vars);
    await waitFor(() => expect(mutate).toHaveBeenCalledTimes(1));
    expect(mutate.mock.calls[0]![0].variables.expectedRevision).toBe("egr1_B");
    expect(within(vars).getByRole("button", { name: "Edit" })).toBeEnabled();

    // Simulate refreshed group with FIRST, then delete FIRST and save: card
    // stays in edit mode with the committed revision (egr1_D).
    act(() =>
      setGroup({
        ...GROUP,
        revision: "egr1_C",
        envVarKeys: ["FIRST"],
        secretFileNames: [],
      }),
    );
    await user.click(within(vars).getByRole("button", { name: "Edit" }));
    await user.click(
      within(vars).getByRole("button", { name: "Delete FIRST" }),
    );
    mutate.mockResolvedValueOnce(accepted("egr1_D", [], []));
    await chooseSave(user, "Save only", vars);
    await waitFor(() => expect(mutate).toHaveBeenCalledTimes(2));
    expect(within(vars).queryByRole("button", { name: "Edit" })).toBeNull();
    expect(
      within(vars).getByRole("button", { name: "Add variable" }),
    ).toBeEnabled();

    // Adding a variable immediately after uses egr1_D without self-conflict.
    await user.click(
      within(vars).getByRole("button", { name: "Add variable" }),
    );
    await user.type(
      within(vars).getByRole("textbox", { name: "Key" }),
      "SECOND",
    );
    await user.type(
      within(vars).getByRole("textbox", { name: "Value for SECOND" }),
      "two",
    );
    mutate.mockResolvedValueOnce(accepted("egr1_E", ["SECOND"], []));
    await chooseSave(user, "Save only", vars);
    await waitFor(() => expect(mutate).toHaveBeenCalledTimes(3));
    expect(mutate.mock.calls[2]![0].variables.expectedRevision).toBe("egr1_D");
  });

  it("keeps empty cards out of edit mode for a Developer in a protected environment or when revision is null", async () => {
    adminOnlyAs("developer");
    const first = renderEditors({
      ...GROUP,
      environmentId: "evm-prod",
      revision: "egr1_A",
      envVarKeys: [],
      secretFileNames: [],
    });
    expect(await editVars()).toBeDisabled();
    expect(
      within(await filesCard()).queryByRole("button", {
        name: "Add secret file",
      }),
    ).toBeNull();
    first.unmount();

    adminOnlyAs("admin");
    renderEditors({
      ...GROUP,
      revision: null,
      envVarKeys: [],
      secretFileNames: [],
    });
    expect(await editVars()).toBeDisabled();
    expect(
      within(await filesCard()).queryByRole("button", {
        name: "Add secret file",
      }),
    ).toBeNull();
  });
});
