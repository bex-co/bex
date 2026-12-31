import { describe, it, expect, vi, beforeEach } from "vitest";
import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { FocusKeeper } from "@/common/components/focus-keeper";
import {
  AutoDeployFieldRow,
  BuildSection,
  type BuildSectionProps,
} from "@/features/services/components/build-deploy-section";
import { DeployCard } from "@/features/services/components/deploy-card";
import { isDockerBuild } from "@/features/services/lib/service-type";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { CREATE_REASON, mockCapabilities } from "@/test/mocks/capabilities";
import { leaveDisabled, press } from "@/test/press";

const setRootDir = vi.fn(async () => true);
const setAutoDeployTrigger = vi.fn(async () => true);
const setPreDeployCommand = vi.fn(async () => true);
const setBuildFilter = vi.fn(async () => true);
const setBuildCommand = vi.fn(async () => true);
const setStartCommand = vi.fn(async () => true);
const setDockerfilePath = vi.fn(async () => true);
const setDockerContext = vi.fn(async () => true);

vi.mock("@/features/services/hooks/use-root-dir", () => ({
  useRootDir: () => ({ setRootDir, busy: false }),
}));

vi.mock("@/features/services/hooks/use-build-filter", () => ({
  useBuildFilter: () => ({ setBuildFilter, busy: false }),
}));

vi.mock("@/features/services/hooks/use-build-command", () => ({
  useBuildCommand: () => ({ setBuildCommand, busy: false }),
}));

const startCommandToasts = vi.hoisted(() => [] as unknown[]);
vi.mock("@/features/services/hooks/use-start-command", () => ({
  useStartCommand: (toasts?: unknown) => {
    startCommandToasts.push(toasts);
    return { setStartCommand, busy: false };
  },
}));

vi.mock("@/features/services/hooks/use-dockerfile-path", () => ({
  useDockerfilePath: () => ({ setDockerfilePath, busy: false }),
}));

vi.mock("@/features/services/hooks/use-docker-context", () => ({
  useDockerContext: () => ({ setDockerContext, busy: false }),
}));

vi.mock("@/features/services/hooks/use-pre-deploy-command", () => ({
  usePreDeployCommand: () => ({ setPreDeployCommand, busy: false }),
}));

vi.mock("@/features/services/hooks/use-auto-deploy", () => ({
  useAutoDeploy: () => ({ setAutoDeployTrigger, busy: false }),
}));

// The Deploy card embeds the Deploy Hook rows (w5/m52), which read useDeployHook.
vi.mock("@/features/services/hooks/use-deploy-hook", () => ({
  useDeployHook: () => ({
    url: "https://api.bex.co/v1/deploy-hooks/dhk-test",
    loading: false,
    error: undefined,
    regenerate: vi.fn(async () => true),
    regenerating: false,
  }),
}));

beforeEach(() => {
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  setRootDir.mockClear();
  setRootDir.mockResolvedValue(true);
  setAutoDeployTrigger.mockClear();
  setAutoDeployTrigger.mockResolvedValue(true);
  setPreDeployCommand.mockClear();
  setPreDeployCommand.mockResolvedValue(true);
  setBuildFilter.mockClear();
  setBuildFilter.mockResolvedValue(true);
  setBuildCommand.mockClear();
  setBuildCommand.mockResolvedValue(true);
  setStartCommand.mockClear();
  setStartCommand.mockResolvedValue(true);
  setDockerfilePath.mockClear();
  setDockerfilePath.mockResolvedValue(true);
  setDockerContext.mockClear();
  setDockerContext.mockResolvedValue(true);
});

type BuildDeploySectionProps = BuildSectionProps & {
  autoDeploy: boolean;
  autoDeployTrigger?: string | null;
  pushDeliveryMethod?: string | null;
  preDeployCommand: string | null;
  showPreDeployCommand: boolean;
  freePlan?: boolean;
  showDeployCard?: boolean;
};

/**
 * A repo-backed service's Build section and its Deploy card, drawn from one
 * service's props as the Settings page draws the two (w1/m1125). A cron job's
 * Deploy is CronDeploySection, so its case passes showDeployCard={false}.
 */
function BuildDeploySection({
  showDeployCard = true,
  autoDeploy,
  autoDeployTrigger,
  pushDeliveryMethod,
  preDeployCommand,
  showPreDeployCommand,
  freePlan,
  ...build
}: BuildDeploySectionProps) {
  return (
    <>
      <BuildSection {...build} />
      {showDeployCard ? (
        <DeployCard
          serviceId={build.serviceId}
          commandKind={isDockerBuild(build) ? "docker" : "start"}
          command={build.startCommand ?? null}
          rootDir={build.rootDir}
          preDeployCommand={preDeployCommand}
          showPreDeployCommand={showPreDeployCommand}
          showCommand={build.showStartCommand ?? false}
          freePlan={freePlan}
          autoDeploy={
            <AutoDeployFieldRow
              serviceId={build.serviceId}
              autoDeploy={autoDeploy}
              autoDeployTrigger={autoDeployTrigger}
              pushDeliveryMethod={pushDeliveryMethod}
            />
          }
          live={build.live ?? true}
        />
      ) : null}
    </>
  );
}

/** Confirm a rebuild-affecting save through the row's AlertDialog. */
async function confirmSave(user: ReturnType<typeof userEvent.setup>) {
  await user.click(screen.getByRole("button", { name: "Save changes" }));
  await user.click(
    within(screen.getByRole("alertdialog")).getByRole("button", {
      name: "Save changes",
    }),
  );
}

describe("BuildDeploySection", () => {
  // w4/548: a change's confirmation promises the current version keeps
  // serving only when a release is live; with nothing live yet it says the
  // change goes live with the next successful deploy or build.
  const LIVE_COPY = {
    build:
      "Existing requests will be drained before old instances are replaced.",
    staticBuild: "Your site keeps serving its current published version",
    start: "In-flight requests finish before old instances are replaced.",
  };
  const NEVER_LIVE =
    "Nothing is serving yet — it goes live when a deploy succeeds.";
  const NEVER_PUBLISHED =
    "Your site isn't published yet — it goes live when this build succeeds.";
  it.each([
    ["Build Command", false, false, LIVE_COPY.build],
    ["Build Command", false, true, NEVER_LIVE],
    ["Build Command", true, false, LIVE_COPY.staticBuild],
    ["Build Command", true, true, NEVER_PUBLISHED],
    ["Start Command", false, false, LIVE_COPY.start],
    ["Start Command", false, true, NEVER_LIVE],
  ] as const)(
    "confirms a %s change (static %s, never live %s) truthfully",
    async (field, staticSite, neverLive, want) => {
      const user = userEvent.setup();
      render(
        <BuildDeploySection
          serviceId="app"
          rootDir="web"
          buildCommand="make"
          startCommand="./serve"
          autoDeploy={false}
          preDeployCommand={null}
          showPreDeployCommand={false}
          showBuildCommand
          showStartCommand={!staticSite}
          staticSite={staticSite}
          live={!neverLive}
        />,
      );
      await user.click(
        screen.getByRole("button", {
          name: new RegExp(`^Edit ${field}$`, "i"),
        }),
      );
      const input = screen.getByDisplayValue(
        {
          "Build Command": "make",
          "Start Command": "./serve",
        }[field],
      );
      await user.type(input, "2");
      await user.click(screen.getByRole("button", { name: "Save changes" }));
      const dialog = await screen.findByRole("alertdialog");
      expect(dialog).toHaveTextContent(want);
    },
  );

  it("confirms a cron job's Build Command change without instance-drain wording (w22/m849)", async () => {
    const user = userEvent.setup();
    render(
      <BuildDeploySection
        serviceId="cron-1"
        rootDir="web"
        buildCommand="make"
        autoDeploy={true}
        preDeployCommand={null}
        showPreDeployCommand={false}
        showDeployCard={false}
        showBuildCommand
        cron
        live
      />,
    );
    await user.click(
      screen.getByRole("button", { name: /^Edit Build Command$/i }),
    );
    await user.type(screen.getByDisplayValue("make"), "2");
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    const dialog = await screen.findByRole("alertdialog");
    expect(dialog).toHaveTextContent(
      "This starts a rebuild with the new build command. Future scheduled runs will use the new build once it succeeds.",
    );
    expect(dialog).not.toHaveTextContent("old instances are replaced");
  });

  it("renders AutoDeployFieldRow as On/Off with the Build-Source hint when buildSourceBacked (w22/m849)", async () => {
    const user = userEvent.setup();
    render(
      <AutoDeployFieldRow
        serviceId="cron-bds"
        autoDeploy={false}
        buildSourceBacked
      />,
    );

    expect(
      screen.getByText(
        "Automatically deploy this service whenever a new build of the linked Build Source succeeds.",
      ),
    ).toBeInTheDocument();
    const select = screen.getByRole("combobox", { name: "Auto-Deploy" });
    expect(select).toBeDisabled();
    expect(select).toHaveTextContent("Off");

    await user.click(screen.getByRole("button", { name: "Edit Auto-Deploy" }));
    await user.click(screen.getByRole("combobox", { name: "Auto-Deploy" }));
    expect(
      screen.getAllByRole("option").map((option) => option.textContent),
    ).toEqual(["On", "Off"]);
    await user.click(screen.getByRole("option", { name: "On" }));
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    expect(setAutoDeployTrigger).toHaveBeenCalledWith("cron-bds", "commit");
  });

  // Render's GatedInput (w1/m1126): on a Free service the Pre-Deploy row is
  // locked whatever it holds, as Render's is (w1/285), and its lock's tooltip
  // says why.
  it.each([
    ["a Free service with no command", true, null, false],
    ["a Free service with a legacy command", true, "npm run migrate", false],
    ["a paid service", false, null, true],
  ])(
    "gates the Pre-Deploy Command on the plan for %s (w8/m131)",
    (_name, freePlan, command, editable) => {
      render(
        <BuildDeploySection
          serviceId="app"
          rootDir={null}
          autoDeploy={false}
          preDeployCommand={command}
          showPreDeployCommand={true}
          freePlan={freePlan}
        />,
      );
      const edit = screen.queryByRole("button", {
        name: "Edit Pre-Deploy Command",
      });
      const lock = screen.queryByRole("button", { name: "Gated feature" });
      expect(edit !== null).toBe(editable);
      expect(lock !== null).toBe(!editable);
      if (!editable) {
        expect(
          screen.getByRole("textbox", { name: "Pre-Deploy Command" }),
        ).toBeDisabled();
      }
      // The reason is the lock's tooltip, never a line under the row.
      expect(
        screen.queryByText(
          "Pre-Deploy Command is available for paid instances only.",
        ),
      ).toBeNull();
    },
  );

  it("shows Render's sentence when the Free Pre-Deploy lock is focused", async () => {
    const user = userEvent.setup();
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={true}
        freePlan
      />,
    );
    const lock = screen.getByRole("button", { name: "Gated feature" });
    // The lock sits inside the input's box, after the input.
    expect(lock.closest("[data-gated-input]")).toContainElement(
      screen.getByRole("textbox", { name: "Pre-Deploy Command" }),
    );
    await user.tab();
    while (document.activeElement !== lock) await user.tab();
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "Pre-Deploy Command is available for paid instances only.",
    );
  });

  it("shows a Free service's legacy Pre-Deploy Command locked, with no Edit", () => {
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        autoDeploy={false}
        preDeployCommand="npm run migrate"
        showPreDeployCommand={true}
        freePlan
      />,
    );
    // The saved command stays readable in the locked input, as on Render;
    // the API or a move to Free from a paid plan clears it.
    const input = screen.getByRole("textbox", { name: "Pre-Deploy Command" });
    expect(input).toHaveValue("npm run migrate");
    expect(input).toBeDisabled();
    expect(input.closest("[data-gated-input]")).toContainElement(
      screen.getByRole("button", { name: "Gated feature" }),
    );
    expect(
      screen.queryByRole("button", { name: "Edit Pre-Deploy Command" }),
    ).toBeNull();
    expect(setPreDeployCommand).not.toHaveBeenCalled();
  });

  // Render's role table gives a Contributor no "Modify service
  // configuration": every row here, Auto-Deploy and Build Filters included,
  // is can_create (w9/m84, w9/m619).
  it("gates every build and deploy setting for a contributor, Auto-Deploy included", () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "CONTRIBUTOR", canCreate: false }),
    );
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={true}
      />,
    );
    // The create-gated rows hide their edit pencil and show the role reason
    // instead of a 403-on-save.
    expect(
      screen.queryByRole("button", { name: "Edit Pre-Deploy Command" }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Edit Auto-Deploy" }),
    ).not.toBeInTheDocument();
    expect(
      screen.getByRole("combobox", { name: "Auto-Deploy" }),
    ).toBeDisabled();
    // Root Directory, Pre-Deploy Command, Auto-Deploy and Build Filters each
    // say why.
    expect(screen.getAllByText(CREATE_REASON).length).toBeGreaterThanOrEqual(4);
  });

  it("leaves Auto-Deploy editable for a developer", () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "DEVELOPER", canManage: false }),
    );
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={true}
      />,
    );
    expect(
      screen.getByRole("button", { name: "Edit Auto-Deploy" }),
    ).toBeInTheDocument();
    expect(screen.queryByText(/can’t make this change/i)).toBeNull();
  });

  it("shows an empty Root Directory input when rootDir is unset", () => {
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={false}
      />,
    );
    expect(screen.getByRole("textbox", { name: "Root Directory" })).toHaveValue(
      "",
    );
  });

  it("shows the current rootDir when set", () => {
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir="backend"
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={false}
      />,
    );
    expect(screen.getByRole("textbox", { name: "Root Directory" })).toHaveValue(
      "backend",
    );
  });

  it("edit -> Verify Settings -> Update Fields saves Root Directory", async () => {
    const user = userEvent.setup();
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={false}
      />,
    );

    await user.click(
      screen.getByRole("button", { name: "Edit Root Directory" }),
    );
    await user.type(screen.getByPlaceholderText("e.g. backend"), "backend");
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    const dialog = await screen.findByRole("dialog", {
      name: "Verify Settings",
    });
    expect(
      within(dialog).getByTestId("rootDir-modal-content"),
    ).toBeInTheDocument();
    expect(within(dialog).getByLabelText("Root Directory")).toHaveValue(
      "backend",
    );
    await user.click(
      within(dialog).getByRole("button", { name: "Update Fields" }),
    );

    expect(setRootDir).toHaveBeenCalledWith("app", "backend");
  });

  it("Verify Settings prefills empty Root Directory when clearing to repository root", async () => {
    const user = userEvent.setup();
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir="backend"
        runtime="node"
        buildCommand="npm ci"
        startCommand="node server.js"
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={false}
        showBuildCommand
        showStartCommand
      />,
    );

    await user.click(
      screen.getByRole("button", { name: "Edit Root Directory" }),
    );
    await user.clear(screen.getByDisplayValue("backend"));
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    const dialog = await screen.findByRole("dialog", {
      name: "Verify Settings",
    });
    expect(within(dialog).getByLabelText("Root Directory")).toHaveValue("");
    expect(within(dialog).getAllByText("$")).toHaveLength(2);
    await user.click(
      within(dialog).getByRole("button", { name: "Update Fields" }),
    );
    expect(setRootDir).toHaveBeenCalledWith("app", "", {
      buildCommand: "npm ci",
      startCommand: "node server.js",
    });
  });

  it("Save is disabled until the draft differs from the current value", async () => {
    const user = userEvent.setup();
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir="backend"
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={false}
      />,
    );

    await user.click(
      screen.getByRole("button", { name: "Edit Root Directory" }),
    );
    expect(screen.getByRole("button", { name: "Save changes" })).toBeDisabled();
  });

  it("cancel discards the draft without calling setRootDir", async () => {
    const user = userEvent.setup();
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={false}
      />,
    );

    await user.click(
      screen.getByRole("button", { name: "Edit Root Directory" }),
    );
    await user.type(screen.getByPlaceholderText("e.g. backend"), "backend");
    await user.click(screen.getByRole("button", { name: "Cancel" }));

    expect(setRootDir).not.toHaveBeenCalled();
    expect(screen.getByRole("textbox", { name: "Root Directory" })).toHaveValue(
      "",
    );
  });

  it("edits and confirms the native Start Command", async () => {
    const user = userEvent.setup();
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        runtime="node"
        startCommand="npm start"
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={false}
        showStartCommand
      />,
    );

    expect(screen.getByText("Start Command")).toBeInTheDocument();
    await user.click(
      screen.getByRole("button", { name: "Edit Start Command" }),
    );
    const input = screen.getByDisplayValue("npm start");
    await user.clear(input);
    await user.type(input, "node server.js");
    await confirmSave(user);

    expect(setStartCommand).toHaveBeenCalledWith("app", "node server.js");
  });

  it("clears the persisted Start Command", async () => {
    const user = userEvent.setup();
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        runtime="node"
        startCommand="npm start"
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={false}
        showStartCommand
      />,
    );

    await user.click(
      screen.getByRole("button", { name: "Edit Start Command" }),
    );
    await user.clear(screen.getByDisplayValue("npm start"));
    await confirmSave(user);

    expect(setStartCommand).toHaveBeenCalledWith("app", "");
  });

  it("shows Dockerfile Path only for Dockerfile builds and persists an edit", async () => {
    const user = userEvent.setup();
    const { rerender } = render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        runtime="node"
        dockerfilePath="stale/Dockerfile"
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={false}
      />,
    );
    expect(screen.queryByText("Dockerfile Path")).not.toBeInTheDocument();

    rerender(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        runtime={null}
        builder="dockerfile"
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={false}
      />,
    );
    expect(screen.getByText("Dockerfile Path")).toBeInTheDocument();

    rerender(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        runtime="docker"
        startCommand={null}
        dockerfilePath="Dockerfile"
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={false}
        showStartCommand
      />,
    );
    expect(screen.getByText("Docker Command")).toBeInTheDocument();
    expect(screen.getByText("Dockerfile Path")).toBeInTheDocument();

    await user.click(
      screen.getByRole("button", { name: "Edit Dockerfile Path" }),
    );
    const input = screen.getByDisplayValue("Dockerfile");
    await user.clear(input);
    await user.type(input, "docker/Dockerfile.prod");
    await confirmSave(user);

    expect(setDockerfilePath).toHaveBeenCalledWith(
      "app",
      "docker/Dockerfile.prod",
    );
  });

  it("shows the Docker Build Context Directory only for Dockerfile builds and persists an edit (w8/m128)", async () => {
    const user = userEvent.setup();
    const { rerender } = render(
      <BuildDeploySection
        serviceId="app"
        rootDir="backend"
        runtime="node"
        dockerContext="stale"
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={false}
      />,
    );
    expect(
      screen.queryByText("Docker Build Context Directory"),
    ).not.toBeInTheDocument();

    rerender(
      <BuildDeploySection
        serviceId="app"
        rootDir="backend"
        runtime="docker"
        dockerfilePath="./Dockerfile"
        dockerContext="."
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={false}
        showDockerfilePath={false}
      />,
    );
    expect(
      screen.queryByText("Docker Build Context Directory"),
    ).not.toBeInTheDocument();

    rerender(
      <BuildDeploySection
        serviceId="app"
        rootDir="backend"
        runtime="docker"
        dockerfilePath="./Dockerfile"
        dockerContext="."
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={false}
      />,
    );
    // Read back as the server reports it: "." is the Root Directory itself.
    expect(
      screen.getByRole("textbox", { name: "Docker Build Context Directory" }),
    ).toHaveValue(".");

    await user.click(
      screen.getByRole("button", {
        name: "Edit Docker Build Context Directory",
      }),
    );
    const input = screen.getByRole("textbox", {
      name: "Docker Build Context Directory",
    });
    await user.clear(input);
    await user.type(input, "ctx");
    await confirmSave(user);

    expect(setDockerContext).toHaveBeenCalledWith("app", "ctx");
    expect(setDockerfilePath).not.toHaveBeenCalled();
  });

  it("keeps the Dockerfile Path draft after a failed mutation", async () => {
    setDockerfilePath.mockResolvedValue(false);
    const user = userEvent.setup();
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        runtime="docker"
        dockerfilePath="Dockerfile"
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={false}
      />,
    );

    await user.click(
      screen.getByRole("button", { name: "Edit Dockerfile Path" }),
    );
    const input = screen.getByDisplayValue("Dockerfile");
    await user.clear(input);
    await user.type(input, "docker/Dockerfile.prod");
    await confirmSave(user);

    expect(screen.getByDisplayValue("docker/Dockerfile.prod")).toBeVisible();
  });

  it("Auto-Deploy is a disabled select; editing to 'On Commit' calls setAutoDeployTrigger(id, 'commit')", async () => {
    const user = userEvent.setup();
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={false}
      />,
    );

    // Render's disabled select, not a switch (w5/m53).
    const select = screen.getByRole("combobox", { name: "Auto-Deploy" });
    expect(select).toBeDisabled();
    expect(select).toHaveTextContent("Off");

    await user.click(screen.getByRole("button", { name: "Edit Auto-Deploy" }));
    await user.click(screen.getByRole("combobox", { name: "Auto-Deploy" }));
    await user.click(screen.getByRole("option", { name: "On Commit" }));
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    expect(setAutoDeployTrigger).toHaveBeenCalledWith("app", "commit");
  });

  it("offers Render's three Auto-Deploy choices and saves After CI Checks Pass", async () => {
    const user = userEvent.setup();
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        autoDeploy={true}
        autoDeployTrigger="commit"
        preDeployCommand={null}
        showPreDeployCommand={false}
      />,
    );

    await user.click(screen.getByRole("button", { name: "Edit Auto-Deploy" }));
    await user.click(screen.getByRole("combobox", { name: "Auto-Deploy" }));
    expect(
      screen.getAllByRole("option").map((option) => option.textContent),
    ).toEqual(["On Commit", "After CI Checks Pass", "Off"]);
    await user.click(
      screen.getByRole("option", { name: "After CI Checks Pass" }),
    );
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    expect(setAutoDeployTrigger).toHaveBeenCalledWith("app", "checksPass");
  });

  it("shows a saved checksPass service as After CI Checks Pass", () => {
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        autoDeploy={true}
        autoDeployTrigger="checksPass"
        preDeployCommand={null}
        showPreDeployCommand={false}
      />,
    );
    expect(
      screen.getByRole("combobox", { name: "Auto-Deploy" }),
    ).toHaveTextContent("After CI Checks Pass");
  });

  it("keeps the saved Auto-Deploy value when setAutoDeployTrigger fails", async () => {
    setAutoDeployTrigger.mockResolvedValue(false);
    const user = userEvent.setup();
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        autoDeploy={true}
        preDeployCommand={null}
        showPreDeployCommand={false}
      />,
    );

    const select = screen.getByRole("combobox", { name: "Auto-Deploy" });
    expect(select).toHaveTextContent("On Commit");

    await user.click(screen.getByRole("button", { name: "Edit Auto-Deploy" }));
    await user.click(screen.getByRole("combobox", { name: "Auto-Deploy" }));
    await user.click(screen.getByRole("option", { name: "Off" }));
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    expect(setAutoDeployTrigger).toHaveBeenCalledWith("app", "off");
    // A failed save keeps the row in edit mode with the draft for a retry (like
    // the other rows); Cancel shows the unchanged saved "On Commit".
    expect(
      screen.getByRole("button", { name: "Save changes" }),
    ).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(
      screen.getByRole("combobox", { name: "Auto-Deploy" }),
    ).toHaveTextContent("On Commit");
  });

  // Auto-Deploy push-source hint (w2/m9, corrected w6/m99). The hint states a
  // MECHANISM, so it may only ever come from the server's per-repo grant answer
  // (pushDeliveryMethod) — never from "the workspace has a connection and the
  // URL says github.com", which promised the GitHub app for repos the
  // installation does not grant and where no push ever arrives. The prop is the
  // whole input: workspace connection state and the picker's granted-repo list
  // reach the hint only through the server's answer, so neither is mocked here.

  // The w2/m9 control case, now asserted rather than assumed: a repo the
  // installation really grants keeps the GitHub-app claim.
  it("names the GitHub app as the push source for a repo the installation grants", () => {
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        autoDeploy={true}
        pushDeliveryMethod="github_app"
        preDeployCommand={null}
        showPreDeployCommand={false}
      />,
    );
    expect(
      screen.getByText(/redeploys automatically via the GitHub app/),
    ).toBeInTheDocument();
  });

  // The live-found regression (w6/m99): connection is live AND the repo is a
  // github.com URL — the two conditions the old heuristic checked — but the
  // installation does not grant this repo, so GitHub never delivers a push
  // event for it. The old code claimed the GitHub app here.
  it("names the manual webhook for a github.com repo the live connection does not grant", () => {
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        autoDeploy={true}
        pushDeliveryMethod="manual_webhook"
        preDeployCommand={null}
        showPreDeployCommand={false}
      />,
    );
    expect(screen.getByText(/manual git webhook/)).toBeInTheDocument();
    expect(screen.queryByText(/via the GitHub app/)).not.toBeInTheDocument();
  });

  it("names the manual webhook as the push source when GitHub is not connected", () => {
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        autoDeploy={true}
        pushDeliveryMethod="manual_webhook"
        preDeployCommand={null}
        showPreDeployCommand={false}
      />,
    );
    expect(screen.getByText(/manual git webhook/)).toBeInTheDocument();
  });

  // w4/483: a multitenant install rejects the shared manual webhook key, so a
  // repo the GitHub App does not cover must not promise a webhook.
  it("says auto-deploy can't run when no push can reach bex", () => {
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        autoDeploy={true}
        pushDeliveryMethod="unavailable"
        preDeployCommand={null}
        showPreDeployCommand={false}
      />,
    );
    expect(
      screen.getByText(/Auto-deploy can't run for this repo/),
    ).toBeInTheDocument();
    expect(screen.queryByText(/manual git webhook/)).not.toBeInTheDocument();
    expect(screen.queryByText(/BEX_WEBHOOK_SECRET/)).not.toBeInTheDocument();
  });

  // GitHub unreachable, and the not-yet-loaded first render: name no mechanism
  // at all rather than pick one and be wrong in whichever direction.
  it.each([
    ["unknown", "unknown" as string | undefined],
    ["not yet loaded", undefined],
  ])("states the uncertainty when delivery is %s", (_label, method) => {
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        autoDeploy={true}
        pushDeliveryMethod={method}
        preDeployCommand={null}
        showPreDeployCommand={false}
      />,
    );
    expect(
      screen.getByText(/Checking how a push to the tracked branch reaches bex/),
    ).toBeInTheDocument();
    expect(screen.queryByText(/via the GitHub app/)).not.toBeInTheDocument();
    expect(screen.queryByText(/manual git webhook/)).not.toBeInTheDocument();
  });

  // Pre-Deploy Command field (w1/m33).
  it("hides the Pre-Deploy Command field when showPreDeployCommand is false", () => {
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        autoDeploy={false}
        preDeployCommand="npm run migrate"
        showPreDeployCommand={false}
      />,
    );
    expect(screen.queryByText("Pre-Deploy Command")).not.toBeInTheDocument();
    expect(
      screen.queryByRole("textbox", { name: "Pre-Deploy Command" }),
    ).not.toBeInTheDocument();
  });

  it("shows the current pre-deploy command, or an empty input when unset", () => {
    const { unmount } = render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        autoDeploy={false}
        preDeployCommand="npm run migrate"
        showPreDeployCommand={true}
      />,
    );
    expect(screen.getByText("Pre-Deploy Command")).toBeInTheDocument();
    expect(
      screen.getByRole("textbox", { name: "Pre-Deploy Command" }),
    ).toHaveValue("npm run migrate");
    unmount();

    render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={true}
      />,
    );
    expect(
      screen.getByRole("textbox", { name: "Pre-Deploy Command" }),
    ).toHaveValue("");
  });

  it("confirms the deploy, then saves the pre-deploy command via setPreDeployCommand (w4/616)", async () => {
    const user = userEvent.setup();
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={true}
      />,
    );

    await user.click(
      screen.getByRole("button", { name: "Edit Pre-Deploy Command" }),
    );
    const input = screen.getByPlaceholderText("e.g. npm run migrate");
    await user.type(input, "  npm run migrate  ");
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    // The save starts a deploy that runs the new command before it goes live.
    const dialog = screen.getByRole("alertdialog");
    expect(
      within(dialog).getByText(/Change the Pre-Deploy Command to/),
    ).toBeInTheDocument();
    expect(
      within(dialog).getByText(/the new command runs before the new release/),
    ).toBeInTheDocument();
    expect(setPreDeployCommand).not.toHaveBeenCalled();
    await user.click(
      within(dialog).getByRole("button", { name: "Save changes" }),
    );

    // A nonblank command reaches the mutation as typed, padding included
    // (w8/m68).
    expect(setPreDeployCommand).toHaveBeenCalledWith(
      "app",
      "  npm run migrate  ",
    );
  });

  // Build Filters editor (w1/m34).
  it("renders the Build Filters editor with both path lists", () => {
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={false}
      />,
    );
    expect(screen.getByText("Included Paths")).toBeInTheDocument();
    expect(screen.getByText("Ignored Paths")).toBeInTheDocument();
    // Save is disabled until the draft differs from the (empty) current filter.
    expect(
      screen.getByRole("button", { name: "Save Build Filters" }),
    ).toBeDisabled();
  });

  it("shows the existing build-filter globs", () => {
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        buildFilter={{ paths: ["src/**"], ignoredPaths: ["docs/**"] }}
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={false}
      />,
    );
    expect(screen.getByDisplayValue("src/**")).toBeInTheDocument();
    expect(screen.getByDisplayValue("docs/**")).toBeInTheDocument();
  });

  it("adds an included path and saves via setBuildFilter", async () => {
    const user = userEvent.setup();
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={false}
      />,
    );

    await user.click(screen.getByRole("button", { name: "Add included path" }));
    await user.type(screen.getByPlaceholderText("e.g. src/**"), "src/**");
    await user.click(
      screen.getByRole("button", { name: "Save Build Filters" }),
    );

    expect(setBuildFilter).toHaveBeenCalledWith("app", ["src/**"], []);
  });

  it("removes an existing ignored path and saves the shortened list", async () => {
    const user = userEvent.setup();
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        buildFilter={{ paths: ["src/**"], ignoredPaths: ["docs/**"] }}
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={false}
      />,
    );

    await user.click(
      screen.getByRole("button", { name: "Remove ignored path" }),
    );
    await user.click(
      screen.getByRole("button", { name: "Save Build Filters" }),
    );

    // Ignored list cleared, included list preserved.
    expect(setBuildFilter).toHaveBeenCalledWith("app", ["src/**"], []);
  });

  it("disables Build Filters for a contributor without can_create (w9/m619)", () => {
    // SetBuildFilter is can_create: Render gives a Contributor no
    // configuration change.
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "CONTRIBUTOR", canCreate: false }),
    );
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={false}
      />,
    );
    expect(
      screen.getByRole("button", { name: "Add included path" }),
    ).toBeDisabled();
    expect(
      screen.getByRole("button", { name: "Add ignored path" }),
    ).toBeDisabled();
    expect(
      screen.getByRole("button", { name: "Save Build Filters" }),
    ).toBeDisabled();
    expect(screen.getAllByText(CREATE_REASON).length).toBeGreaterThan(0);
    expect(screen.queryByText(/can only view this service/i)).toBeNull();
  });

  it("does not claim a role while the capability is still checking", () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ canCreate: false, loading: true, loaded: false }),
    );
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={false}
      />,
    );
    // Held, fail-closed, but with no role sentence.
    expect(
      screen.getByRole("button", { name: "Add included path" }),
    ).toBeDisabled();
    expect(screen.queryByText(/can’t make this change/i)).toBeNull();
  });

  it("lets a developer save Build Filters (can_create)", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "DEVELOPER", canManage: false }),
    );
    const user = userEvent.setup();
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={false}
      />,
    );
    await user.click(screen.getByRole("button", { name: "Add included path" }));
    await user.type(screen.getByPlaceholderText("e.g. src/**"), "src/**");
    await user.click(
      screen.getByRole("button", { name: "Save Build Filters" }),
    );
    expect(setBuildFilter).toHaveBeenCalledWith("app", ["src/**"], []);
  });

  it("shows the Build Command editor only when showBuildCommand is true (w7/m41)", async () => {
    const user = userEvent.setup();
    const { rerender } = render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        buildCommand={null}
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={false}
      />,
    );
    expect(screen.queryByText("Build Command")).not.toBeInTheDocument();

    rerender(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        buildCommand="npm run build"
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={false}
        showBuildCommand
      />,
    );
    expect(screen.getByText("Build Command")).toBeInTheDocument();
    expect(screen.getByRole("textbox", { name: "Build Command" })).toHaveValue(
      "npm run build",
    );

    await user.click(
      screen.getByRole("button", { name: "Edit build command" }),
    );
    const input = screen.getByDisplayValue("npm run build");
    await user.clear(input);
    await user.type(input, "yarn build");
    await confirmSave(user);

    expect(setBuildCommand).toHaveBeenCalledWith("app", "yarn build");
  });

  // w3-routine/261: only a static site's command may be blank, and a blank runs
  // no command rather than a default one.
  it.each([
    ["a native service", false],
    ["a static site", true],
  ])(
    "offers a blank Build Command only where it saves: %s",
    (_, staticSite) => {
      render(
        <BuildDeploySection
          serviceId="app"
          rootDir={null}
          buildCommand="npm run build"
          autoDeploy={false}
          preDeployCommand={null}
          showPreDeployCommand={false}
          showBuildCommand
          staticSite={staticSite}
        />,
      );
      const help =
        "bex runs this command to build your app before each deploy.";
      expect(
        screen.getByText(
          staticSite ? `${help} Leave blank to skip the build command.` : help,
        ),
      ).toBeInTheDocument();
    },
  );

  // w6/m782: Render's Settings refuse a blank Build Command on every type but
  // a static site ("Cannot be blank"), though its API and bex-api take one.
  it.each([
    ["a native service", false],
    ["a static site", true],
  ])(
    "refuses a blank Build Command unless the service is a static site: %s",
    async (_, staticSite) => {
      const user = userEvent.setup();
      render(
        <BuildDeploySection
          serviceId="app"
          rootDir={null}
          buildCommand="npm run build"
          autoDeploy={false}
          preDeployCommand={null}
          showPreDeployCommand={false}
          showBuildCommand
          staticSite={staticSite}
        />,
      );

      await user.click(
        screen.getByRole("button", { name: "Edit build command" }),
      );
      await user.clear(screen.getByDisplayValue("npm run build"));
      await user.type(
        screen.getByRole("textbox", { name: "Build Command" }),
        "  ",
      );

      if (!staticSite) {
        expect(screen.getByRole("alert")).toHaveTextContent("Cannot be blank");
        expect(
          screen.getByRole("button", { name: "Save changes" }),
        ).toBeDisabled();
        expect(setBuildCommand).not.toHaveBeenCalled();
        return;
      }
      expect(screen.queryByText("Cannot be blank")).not.toBeInTheDocument();
      await confirmSave(user);
      expect(setBuildCommand).toHaveBeenCalledWith("app", "");
    },
  );

  it("tells a static site its published version keeps serving; Cancel saves nothing (w4/246)", async () => {
    const user = userEvent.setup();
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        buildCommand="npm run build"
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={false}
        showBuildCommand
        staticSite
      />,
    );

    await user.click(
      screen.getByRole("button", { name: "Edit build command" }),
    );
    const input = screen.getByDisplayValue("npm run build");
    await user.clear(input);
    await user.type(input, "yarn build");
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    const dialog = screen.getByRole("alertdialog");
    expect(
      within(dialog).getByText(/keeps serving its current published version/),
    ).toBeInTheDocument();
    expect(within(dialog).queryByText(/drained/)).not.toBeInTheDocument();

    await user.click(within(dialog).getByRole("button", { name: "Cancel" }));
    expect(setBuildCommand).not.toHaveBeenCalled();

    await confirmSave(user);
    expect(setBuildCommand).toHaveBeenCalledTimes(1);
    expect(setBuildCommand).toHaveBeenCalledWith("app", "yarn build");
  });

  // Root-dir command prompt prefix (w5/m51).
  it("renders a '<rootDir>/ $' prompt on Build, Start, and Pre-Deploy inputs", () => {
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir="backend"
        runtime="node"
        buildCommand="yarn build"
        startCommand="npm start"
        preDeployCommand="npm run migrate"
        autoDeploy={false}
        showPreDeployCommand={true}
        showStartCommand
        showBuildCommand
      />,
    );
    // Build, Start, and Pre-Deploy each carry the same root-relative prompt.
    expect(screen.getAllByText("backend/ $")).toHaveLength(3);
  });

  it("falls back to a bare '$' prompt when no root dir is set", () => {
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        runtime="node"
        buildCommand="yarn build"
        startCommand="npm start"
        preDeployCommand={null}
        autoDeploy={false}
        showPreDeployCommand={false}
        showStartCommand
        showBuildCommand
      />,
    );
    // Build + Start both show the bare prompt; none show a rootDir prefix.
    expect(screen.getAllByText("$")).toHaveLength(2);
  });

  // w4/357: a Docker Command save toasted "Start Command updated.", naming a
  // field the card never showed. Each kind passes the toasts for its own label.
  it.each([
    ["node", "services.startCommandSuccess", "services.startCommandError"],
    ["docker", "services.dockerCommandSuccess", "services.dockerCommandError"],
  ])(
    "a %s service's command save toasts its own field",
    (runtime, success, error) => {
      startCommandToasts.length = 0;
      render(
        <BuildDeploySection
          serviceId="app"
          rootDir={null}
          runtime={runtime}
          startCommand="bin/run"
          preDeployCommand={null}
          autoDeploy={false}
          showPreDeployCommand={false}
          showStartCommand
        />,
      );
      expect(startCommandToasts.at(-1)).toEqual({ success, error });
    },
  );

  it("shows no prompt on the Docker Command (the container's argv, not a rootDir shell command)", () => {
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir="backend"
        runtime="docker"
        startCommand="bin/run"
        preDeployCommand={null}
        autoDeploy={false}
        showPreDeployCommand={false}
        showStartCommand
      />,
    );
    expect(screen.getByText("Docker Command")).toBeInTheDocument();
    expect(screen.queryByText("backend/ $")).not.toBeInTheDocument();
  });

  // w3-routine/253: the hint said the command overrides only the image's CMD,
  // so a user wrote ENTRYPOINT arguments (`--port 8080`) and the deploy ran
  // `--port` as the program. The command replaces ENTRYPOINT and CMD alike
  // (deployment_projection.go appContainer), and Render's hint says so.
  it.each(["docker", "image"] as const)(
    "the Docker Command hint (%s) says it overrides CMD and ENTRYPOINT",
    (commandKind) => {
      render(
        <DeployCard
          serviceId="app"
          commandKind={commandKind}
          command={null}
          preDeployCommand={null}
          showPreDeployCommand={false}
          showCommand
        />,
      );
      expect(screen.getByText("Docker Command")).toBeInTheDocument();
      expect(
        screen.getByText(
          "Optionally override your Dockerfile's CMD and ENTRYPOINT instructions with a different command to start your service.",
        ),
      ).toBeInTheDocument();
    },
  );
});

// w4/281: the Auto-Deploy row kept its own useState copy of the saved value, so
// a poll (or another tab's save) reaching this mounted section changed nothing
// until a full reload — the untouched row, its Edit baseline and Cancel all
// showed the stale value.
describe("Auto-Deploy — saved value refresh (w4/281)", () => {
  const section = (autoDeploy: boolean, rootDir: string | null = null) => (
    <BuildDeploySection
      serviceId="app"
      rootDir={rootDir}
      autoDeploy={autoDeploy}
      preDeployCommand={null}
      showPreDeployCommand={false}
    />
  );
  const select = () => screen.getByRole("combobox", { name: "Auto-Deploy" });
  const save = () => screen.getByRole("button", { name: "Save changes" });

  it("an untouched row follows newer saved values in both directions", async () => {
    const user = userEvent.setup();
    const view = render(section(false));
    expect(select()).toHaveTextContent("Off");

    view.rerender(section(true));
    expect(select()).toHaveTextContent("On Commit");

    // Edit starts from the newer value: re-choosing it is not a change.
    await user.click(screen.getByRole("button", { name: "Edit Auto-Deploy" }));
    expect(select()).toHaveTextContent("On Commit");
    expect(save()).toBeDisabled();
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(select()).toHaveTextContent("On Commit");

    view.rerender(section(false));
    expect(select()).toHaveTextContent("Off");
    await user.click(screen.getByRole("button", { name: "Edit Auto-Deploy" }));
    expect(save()).toBeDisabled();
    await user.click(select());
    await user.click(screen.getByRole("option", { name: "On Commit" }));
    expect(save()).toBeEnabled();
  });

  it("keeps an open draft across a saved-value read, and Cancel returns to the latest value", async () => {
    const user = userEvent.setup();
    const view = render(section(false));

    await user.click(screen.getByRole("button", { name: "Edit Auto-Deploy" }));
    await user.click(select());
    await user.click(screen.getByRole("option", { name: "On Commit" }));

    // An unrelated read leaves the draft alone.
    view.rerender(section(false, "apps/web"));
    expect(select()).toHaveTextContent("On Commit");
    expect(save()).toBeEnabled();

    // Another tab saved On Commit: the draft now matches the stored value.
    view.rerender(section(true, "apps/web"));
    expect(select()).toHaveTextContent("On Commit");
    expect(save()).toBeDisabled();

    // Cancel shows the latest saved value, not the one the edit began from.
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(select()).toHaveTextContent("On Commit");
  });
});

// w4/274: an untouched Build Filters editor kept its mount-time lists after a
// newer saved filter arrived (another tab), so it offered them as an unsaved
// change whose Save rolled the newer filter back.
describe("BuildFilterEditor — saved filter refresh (w4/274)", () => {
  type Filter = { paths: string[]; ignoredPaths: string[] } | null;
  const section = (buildFilter: Filter) => (
    <BuildDeploySection
      serviceId="app"
      rootDir={null}
      buildFilter={buildFilter}
      autoDeploy={false}
      preDeployCommand={null}
      showPreDeployCommand={false}
    />
  );
  const save = () => screen.getByRole("button", { name: "Save Build Filters" });
  const cancel = () => screen.queryByRole("button", { name: "Cancel" });
  const included = () =>
    screen
      .queryAllByPlaceholderText("e.g. src/**")
      .map((input) => (input as HTMLInputElement).value);
  const ignored = () =>
    screen
      .queryAllByPlaceholderText("e.g. docs/**")
      .map((input) => (input as HTMLInputElement).value);

  it("an untouched draft adopts a newer saved filter and stays clean", () => {
    const view = render(
      section({ paths: ["site/**", "docs/a b.md"], ignoredPaths: ["**/*.md"] }),
    );

    view.rerender(
      section({
        paths: ["site/index.html", "docs/a b.md"],
        ignoredPaths: ["**/*.md"],
      }),
    );
    expect(included()).toEqual(["site/index.html", "docs/a b.md"]);
    expect(save()).toBeDisabled();
    expect(cancel()).toBeNull();

    view.rerender(
      section({ paths: ["site/index.html"], ignoredPaths: ["docs/**"] }),
    );
    expect(ignored()).toEqual(["docs/**"]);
    expect(save()).toBeDisabled();

    view.rerender(section(null));
    expect(included()).toEqual([]);
    expect(ignored()).toEqual([]);
    expect(save()).toBeDisabled();

    view.rerender(section({ paths: ["src/**"], ignoredPaths: [] }));
    expect(included()).toEqual(["src/**"]);
    expect(save()).toBeDisabled();
  });

  it("a real edit survives refreshes, keeps focus, and Cancel adopts the latest", async () => {
    const user = userEvent.setup();
    const view = render(
      section({ paths: ["site/**"], ignoredPaths: ["**/*.md"] }),
    );
    const input = screen.getByDisplayValue("site/**");
    await user.clear(input);
    await user.type(input, "qa-unsaved/**");

    view.rerender(section({ paths: ["site/**"], ignoredPaths: ["**/*.md"] }));
    view.rerender(section(null));
    expect(included()).toEqual(["qa-unsaved/**"]);
    expect(ignored()).toEqual(["**/*.md"]);
    expect(input).toHaveFocus();
    expect(save()).toBeEnabled();

    await user.click(cancel()!);
    expect(included()).toEqual([]);
    expect(ignored()).toEqual([]);
    expect(save()).toBeDisabled();
  });

  it("keeps typing done while a save is pending, adopting the saved lists otherwise", async () => {
    const user = userEvent.setup();
    let settle: (ok: boolean) => void = () => {};
    setBuildFilter.mockImplementationOnce(
      () => new Promise<boolean>((resolve) => (settle = resolve)),
    );
    const view = render(section({ paths: ["site/**"], ignoredPaths: [] }));
    const input = screen.getByDisplayValue("site/**");
    await user.type(input, "  ");
    await user.click(save());
    expect(setBuildFilter).toHaveBeenCalledWith("app", ["site/**"], []);

    await user.type(input, "x");
    view.rerender(section({ paths: ["site/**"], ignoredPaths: [] }));
    await act(async () => settle(true));
    expect(included()).toEqual(["site/**  x"]);
    expect(save()).toBeEnabled();
  });

  it("adopts the normalized lists after an accepted save with no later typing", async () => {
    const user = userEvent.setup();
    const view = render(section({ paths: ["site/**"], ignoredPaths: [] }));
    await user.type(screen.getByDisplayValue("site/**"), "  ");
    await user.click(save());
    view.rerender(section({ paths: ["site/**"], ignoredPaths: [] }));
    expect(included()).toEqual(["site/**"]);
    expect(save()).toBeDisabled();
  });
});

describe("Build Filters by keyboard (w3-routine/354)", () => {
  type Filter = NonNullable<BuildSectionProps["buildFilter"]>;
  const page = (buildFilter: Filter) => (
    <>
      <FocusKeeper />
      <BuildSection serviceId="app" rootDir="web" buildFilter={buildFilter} />
    </>
  );
  const button = (name: string) => screen.getByRole("button", { name });
  const save = () => button("Save Build Filters");

  it.each([
    { add: "Add included path", field: "Included Paths" },
    { add: "Add ignored path", field: "Ignored Paths" },
  ])("$add goes on in the row it adds", async ({ add, field }) => {
    const user = userEvent.setup();
    render(page({ paths: ["src/**"], ignoredPaths: ["docs/**"] }));
    await press(user, button(add));
    const [, added] = screen.getAllByRole("textbox", { name: field });
    expect(added).toHaveFocus();
    expect(added).toHaveValue("");
  });

  it.each([
    { left: ["src/**"], next: () => screen.getByDisplayValue("src/**") },
    { left: [], next: () => button("Add included path") },
  ])(
    "Save goes on to the first control that is on, with $left.length included paths",
    async ({ left, next }) => {
      const user = userEvent.setup();
      const view = render(page({ paths: left, ignoredPaths: ["docs/**"] }));
      await press(user, button("Remove ignored path"));
      await press(user, save());
      expect(setBuildFilter).toHaveBeenCalledWith("app", left, []);
      view.rerender(page({ paths: left, ignoredPaths: [] }));
      leaveDisabled();
      await waitFor(() => expect(next()).toHaveFocus());
      expect(save()).toBeDisabled();
    },
  );

  it("by mouse, neither moves the focus", async () => {
    const user = userEvent.setup();
    const view = render(page({ paths: ["src/**"], ignoredPaths: [] }));
    await user.click(button("Add ignored path"));
    expect(button("Add ignored path")).toHaveFocus();
    await user.type(
      screen.getByRole("textbox", { name: "Ignored Paths" }),
      "docs/**",
    );
    await user.click(save());
    view.rerender(page({ paths: ["src/**"], ignoredPaths: ["docs/**"] }));
    leaveDisabled();
    await act(() => new Promise((done) => setTimeout(done, 200)));
    expect(document.body).toHaveFocus();
  });
});

// w21/045: a build setting the server would refuse is marked in its row, with
// Save held and no "the service rebuilds and redeploys" confirmation, instead of
// a toast naming the wire field after the round trip.
describe("build setting row validation (w21/045)", () => {
  const section = (
    props: Partial<Parameters<typeof BuildDeploySection>[0]>,
  ) => (
    <BuildDeploySection
      serviceId="app"
      rootDir="backend"
      runtime="docker"
      startCommand={null}
      dockerfilePath="Dockerfile"
      dockerContext="."
      autoDeploy={false}
      preDeployCommand={null}
      showPreDeployCommand={false}
      showStartCommand
      {...props}
    />
  );

  async function editRow(
    user: ReturnType<typeof userEvent.setup>,
    label: string,
    value: string,
  ) {
    await user.click(screen.getByRole("button", { name: `Edit ${label}` }));
    const input = screen.getByRole("textbox", { name: label });
    await user.clear(input);
    await user.type(input, value);
    return input;
  }

  it.each([
    [
      "Root Directory",
      "../x",
      "Must stay inside the repository: no .. segment",
    ],
    [
      "Dockerfile Path",
      "../Dockerfile",
      "Must stay inside the repository: no .. segment",
    ],
    [
      "Docker Build Context Directory",
      "../ctx",
      "Must stay inside the repository: no .. segment",
    ],
    ["Root Directory", "src\\app", "Use / as the path separator, not \\"],
    [
      "Dockerfile Path",
      "/Dockerfile",
      "Must be relative to the repository, not start with /",
    ],
    [
      "Dockerfile Path",
      "docker//Dockerfile",
      "Must not have an empty segment: no // and no trailing /",
    ],
  ])("marks %s %j and holds Save", async (label, value, message) => {
    const user = userEvent.setup();
    render(section({}));
    const input = await editRow(user, label, value);

    expect(input).toHaveAttribute("aria-invalid", "true");
    // After the row's help (w22/170).
    expect(input).toHaveAccessibleDescription(expect.stringContaining(message));
    expect(screen.getByRole("button", { name: "Save changes" })).toBeDisabled();
    // The rebuild confirmation never opens for a value that can never build.
    await user.type(input, "{Enter}");
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    expect(setRootDir).not.toHaveBeenCalled();
    expect(setDockerfilePath).not.toHaveBeenCalled();
    expect(setDockerContext).not.toHaveBeenCalled();
  });

  it("marks a 513-byte directory with its own reason", async () => {
    const user = userEvent.setup();
    render(section({}));
    const input = screen.getByRole("button", { name: "Edit Root Directory" });
    await user.click(input);
    fireEvent.change(screen.getByRole("textbox", { name: "Root Directory" }), {
      target: { value: "a".repeat(513) },
    });
    expect(
      screen.getByRole("textbox", { name: "Root Directory" }),
    ).toHaveAccessibleDescription(expect.stringContaining("At most 512 bytes"));
  });

  it.each(["./", "server/", "a//b"])(
    "still saves the Root Directory spelling %j, which the server normalizes",
    async (value) => {
      const user = userEvent.setup();
      render(section({}));
      await editRow(user, "Root Directory", value);
      expect(
        screen.getByRole("textbox", { name: "Root Directory" }),
      ).not.toHaveAttribute("aria-invalid");
      await user.click(screen.getByRole("button", { name: "Save changes" }));
      const dialog = await screen.findByRole("dialog", {
        name: "Verify Settings",
      });
      await user.click(
        within(dialog).getByRole("button", { name: "Update Fields" }),
      );
      expect(setRootDir).toHaveBeenCalledWith("app", value, {
        dockerfilePath: "Dockerfile",
        dockerContext: ".",
        dockerCommand: "",
      });
    },
  );

  it.each(["./", "backend/", "./backend/"])(
    "still saves the Docker Build Context spelling %j, which the server normalizes (w8/292)",
    async (value) => {
      const user = userEvent.setup();
      render(section({}));
      await editRow(user, "Docker Build Context Directory", value);
      expect(
        screen.getByRole("textbox", { name: "Docker Build Context Directory" }),
      ).not.toHaveAttribute("aria-invalid");
      await confirmSave(user);
      expect(setDockerContext).toHaveBeenCalledWith("app", value);
    },
  );

  it("marks an unclosed [ in a Build Filter pattern and holds its Save", async () => {
    const user = userEvent.setup();
    render(section({}));
    await user.click(screen.getByRole("button", { name: "Add included path" }));
    const input = screen.getByPlaceholderText("e.g. src/**");
    // user-event reads a lone [ as a key descriptor; [[ types the character.
    await user.type(input, "[[");

    expect(input).toHaveAttribute("aria-invalid", "true");
    expect(input).toHaveAccessibleDescription("A [ is never closed by a ]");
    expect(
      screen.getByRole("button", { name: "Save Build Filters" }),
    ).toBeDisabled();
    expect(setBuildFilter).not.toHaveBeenCalled();

    await user.clear(input);
    await user.type(input, "src/**");
    expect(input).not.toHaveAttribute("aria-invalid");
    await user.click(
      screen.getByRole("button", { name: "Save Build Filters" }),
    );
    expect(setBuildFilter).toHaveBeenCalledWith("app", ["src/**"], []);
  });
});

// w35/m1081: Render's Verify Settings dialog on Root Directory change.
describe("Verify Settings dialog on Root Directory change (w35/m1081)", () => {
  it("opens for a native service with Build Command and Start Command, updates prefixes live, and saves in one write", async () => {
    const user = userEvent.setup();
    render(
      <BuildDeploySection
        serviceId="svc-native"
        rootDir={null}
        runtime="node"
        buildCommand="npm install"
        startCommand="node index.js"
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={false}
        showBuildCommand
        showStartCommand
      />,
    );

    await user.click(
      screen.getByRole("button", { name: "Edit Root Directory" }),
    );
    await user.type(
      screen.getByRole("textbox", { name: "Root Directory" }),
      "backend",
    );
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    const dialog = await screen.findByRole("dialog", {
      name: "Verify Settings",
    });
    expect(
      within(dialog).getByText(
        "The settings below are relative to the root directory. Please review and update your settings as required.",
      ),
    ).toBeInTheDocument();
    expect(
      within(dialog).getByTestId("rootDir-modal-content"),
    ).toBeInTheDocument();
    expect(within(dialog).getByLabelText("Root Directory")).toHaveValue(
      "backend",
    );
    expect(within(dialog).getByLabelText("Build Command")).toHaveValue(
      "npm install",
    );
    expect(within(dialog).getByLabelText("Start Command")).toHaveValue(
      "node index.js",
    );
    expect(within(dialog).getAllByText("backend/ $")).toHaveLength(2);
    expect(
      within(dialog).queryByLabelText("Publish Directory"),
    ).not.toBeInTheDocument();
    expect(
      within(dialog).queryByLabelText("Dockerfile Path"),
    ).not.toBeInTheDocument();
    expect(
      within(dialog).queryByLabelText("Docker Build Context Directory"),
    ).not.toBeInTheDocument();
    expect(
      within(dialog).queryByLabelText("Docker Command"),
    ).not.toBeInTheDocument();

    // Updating Root Directory inside the dialog updates the command prompts live.
    const modalRoot = within(dialog).getByLabelText("Root Directory");
    await user.clear(modalRoot);
    await user.type(modalRoot, "services/api");
    expect(within(dialog).getAllByText("services/api/ $")).toHaveLength(2);

    // Blank Build Command or Start Command disables Update Fields.
    const modalBuild = within(dialog).getByLabelText("Build Command");
    await user.clear(modalBuild);
    expect(
      within(dialog).getByRole("button", { name: "Update Fields" }),
    ).toBeDisabled();
    await user.type(modalBuild, "npm ci");

    const modalStart = within(dialog).getByLabelText("Start Command");
    await user.clear(modalStart);
    expect(
      within(dialog).getByRole("button", { name: "Update Fields" }),
    ).toBeDisabled();
    await user.type(modalStart, "node server.js");

    await user.click(
      within(dialog).getByRole("button", { name: "Update Fields" }),
    );
    expect(setRootDir).toHaveBeenCalledTimes(1);
    expect(setRootDir).toHaveBeenCalledWith("svc-native", "services/api", {
      buildCommand: "npm ci",
      startCommand: "node server.js",
    });
  });

  it("opens for a static site with optional Build Command and required Publish Directory", async () => {
    const user = userEvent.setup();
    render(
      <BuildDeploySection
        serviceId="svc-static"
        rootDir={null}
        buildCommand="npm run build"
        publishPath="dist"
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={false}
        showBuildCommand
        showDockerfilePath={false}
        staticSite
      />,
    );

    await user.click(
      screen.getByRole("button", { name: "Edit Root Directory" }),
    );
    await user.type(
      screen.getByRole("textbox", { name: "Root Directory" }),
      "apps/docs",
    );
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    const dialog = await screen.findByRole("dialog", {
      name: "Verify Settings",
    });
    expect(within(dialog).getByLabelText("Build Command")).toHaveValue(
      "npm run build",
    );
    expect(within(dialog).getByLabelText("Publish Directory")).toHaveValue(
      "dist",
    );
    expect(within(dialog).getByText("apps/docs/ $")).toBeInTheDocument();
    expect(within(dialog).getByText("apps/docs/")).toBeInTheDocument();
    expect(
      within(dialog).queryByLabelText("Start Command"),
    ).not.toBeInTheDocument();
    expect(
      within(dialog).queryByLabelText("Dockerfile Path"),
    ).not.toBeInTheDocument();

    // Blank Build Command stays allowed on a static site; blank Publish Directory does not.
    await user.clear(within(dialog).getByLabelText("Build Command"));
    const publishInput = within(dialog).getByLabelText("Publish Directory");
    await user.clear(publishInput);
    expect(
      within(dialog).getByRole("button", { name: "Update Fields" }),
    ).toBeDisabled();
    await user.type(publishInput, "public");

    await user.click(
      within(dialog).getByRole("button", { name: "Update Fields" }),
    );
    expect(setRootDir).toHaveBeenCalledTimes(1);
    expect(setRootDir).toHaveBeenCalledWith("svc-static", "apps/docs", {
      buildCommand: "",
      publishPath: "public",
    });
  });

  it("opens for a Docker service with Dockerfile Path, Docker Build Context Directory, and Docker Command", async () => {
    const user = userEvent.setup();
    render(
      <BuildDeploySection
        serviceId="svc-docker"
        rootDir={null}
        runtime="docker"
        dockerfilePath="./Dockerfile"
        dockerContext="."
        startCommand="./serve"
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={false}
        showStartCommand
        showDockerfilePath
      />,
    );

    await user.click(
      screen.getByRole("button", { name: "Edit Root Directory" }),
    );
    await user.type(
      screen.getByRole("textbox", { name: "Root Directory" }),
      "services/worker",
    );
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    const dialog = await screen.findByRole("dialog", {
      name: "Verify Settings",
    });
    expect(within(dialog).getByLabelText("Dockerfile Path")).toHaveValue(
      "./Dockerfile",
    );
    expect(
      within(dialog).getByLabelText("Docker Build Context Directory"),
    ).toHaveValue(".");
    expect(within(dialog).getByLabelText("Docker Command")).toHaveValue(
      "./serve",
    );
    expect(
      within(dialog).queryByLabelText("Build Command"),
    ).not.toBeInTheDocument();
    expect(
      within(dialog).queryByLabelText("Start Command"),
    ).not.toBeInTheDocument();

    // Blank Dockerfile Path or Docker Build Context Directory disables Update Fields (w35/m1117).
    const dfInput = within(dialog).getByLabelText("Dockerfile Path");
    await user.clear(dfInput);
    expect(dfInput).toHaveAccessibleDescription("Cannot be blank");
    expect(
      within(dialog).getByRole("button", { name: "Update Fields" }),
    ).toBeDisabled();

    await user.type(dfInput, "../bad");
    expect(
      within(dialog).getByRole("button", { name: "Update Fields" }),
    ).toBeDisabled();

    await user.clear(dfInput);
    await user.type(dfInput, "Dockerfile.prod");
    const ctxInput = within(dialog).getByLabelText(
      "Docker Build Context Directory",
    );
    await user.clear(ctxInput);
    expect(ctxInput).toHaveAccessibleDescription("Cannot be blank");
    expect(
      within(dialog).getByRole("button", { name: "Update Fields" }),
    ).toBeDisabled();

    await user.type(ctxInput, "ctx");
    const cmdInput = within(dialog).getByLabelText("Docker Command");
    await user.clear(cmdInput);
    await user.type(cmdInput, "./worker --fast");

    await user.click(
      within(dialog).getByRole("button", { name: "Update Fields" }),
    );
    expect(setRootDir).toHaveBeenCalledTimes(1);
    expect(setRootDir).toHaveBeenCalledWith("svc-docker", "services/worker", {
      dockerfilePath: "Dockerfile.prod",
      dockerContext: "ctx",
      dockerCommand: "./worker --fast",
    });
  });

  it("prefills ./Dockerfile and . in Verify Settings for a default-Dockerfile service even when legacy props omit them (w35/m1117)", async () => {
    const user = userEvent.setup();
    render(
      <BuildDeploySection
        serviceId="svc-docker-default"
        rootDir={null}
        runtime="docker"
        dockerfilePath={null}
        dockerContext={null}
        startCommand={null}
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={false}
        showStartCommand
        showDockerfilePath
      />,
    );

    await user.click(
      screen.getByRole("button", { name: "Edit Root Directory" }),
    );
    await user.type(
      screen.getByRole("textbox", { name: "Root Directory" }),
      "apps/api",
    );
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    const dialog = await screen.findByRole("dialog", {
      name: "Verify Settings",
    });
    expect(within(dialog).getByLabelText("Dockerfile Path")).toHaveValue(
      "./Dockerfile",
    );
    expect(
      within(dialog).getByLabelText("Docker Build Context Directory"),
    ).toHaveValue(".");
    const submit = within(dialog).getByRole("button", {
      name: "Update Fields",
    });
    expect(submit).toBeEnabled();
    await user.click(submit);

    expect(setRootDir).toHaveBeenCalledWith("svc-docker-default", "apps/api", {
      dockerfilePath: "./Dockerfile",
      dockerContext: ".",
      dockerCommand: "",
    });
  });

  it("opens for native and Docker cron jobs with their Command / Docker Command", async () => {
    const user = userEvent.setup();
    const { unmount } = render(
      <BuildDeploySection
        serviceId="crn-native"
        rootDir={null}
        runtime="node"
        buildCommand="npm ci"
        startCommand="node job.js"
        command="node override.js"
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={false}
        showDeployCard={false}
        showBuildCommand
        cron
      />,
    );

    await user.click(
      screen.getByRole("button", { name: "Edit Root Directory" }),
    );
    await user.type(
      screen.getByRole("textbox", { name: "Root Directory" }),
      "jobs",
    );
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    const nativeDialog = await screen.findByRole("dialog", {
      name: "Verify Settings",
    });
    expect(within(nativeDialog).getByLabelText("Build Command")).toHaveValue(
      "npm ci",
    );
    expect(within(nativeDialog).getByLabelText("Command")).toHaveValue(
      "node override.js",
    );
    await user.click(
      within(nativeDialog).getByRole("button", { name: "Update Fields" }),
    );
    expect(setRootDir).toHaveBeenCalledWith("crn-native", "jobs", {
      buildCommand: "npm ci",
      startCommand: "node override.js",
    });
    unmount();

    setRootDir.mockClear();
    render(
      <BuildDeploySection
        serviceId="crn-docker"
        rootDir={null}
        runtime="docker"
        dockerfilePath="Dockerfile.cron"
        dockerContext="."
        command="./run-cron"
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={false}
        showDeployCard={false}
        showDockerfilePath
        cron
      />,
    );

    await user.click(
      screen.getByRole("button", { name: "Edit Root Directory" }),
    );
    await user.type(
      screen.getByRole("textbox", { name: "Root Directory" }),
      "cron",
    );
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    const dockerDialog = await screen.findByRole("dialog", {
      name: "Verify Settings",
    });
    expect(within(dockerDialog).getByLabelText("Dockerfile Path")).toHaveValue(
      "Dockerfile.cron",
    );
    expect(within(dockerDialog).getByLabelText("Docker Command")).toHaveValue(
      "./run-cron",
    );
    await user.click(
      within(dockerDialog).getByRole("button", { name: "Update Fields" }),
    );
    expect(setRootDir).toHaveBeenCalledWith("crn-docker", "cron", {
      dockerfilePath: "Dockerfile.cron",
      dockerContext: ".",
      dockerCommand: "./run-cron",
    });
  });

  it("closing Verify Settings via Cancel or Escape saves nothing and discards modal edits", async () => {
    const user = userEvent.setup();
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        runtime="node"
        buildCommand="npm ci"
        startCommand="node index.js"
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={false}
        showBuildCommand
        showStartCommand
      />,
    );

    await user.click(
      screen.getByRole("button", { name: "Edit Root Directory" }),
    );
    await user.type(
      screen.getByRole("textbox", { name: "Root Directory" }),
      "backend",
    );
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    const dialog = await screen.findByRole("dialog", {
      name: "Verify Settings",
    });
    const modalBuild = within(dialog).getByLabelText("Build Command");
    await user.clear(modalBuild);
    await user.type(modalBuild, "discarded-cmd");
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }));

    expect(
      screen.queryByRole("dialog", { name: "Verify Settings" }),
    ).not.toBeInTheDocument();
    expect(setRootDir).not.toHaveBeenCalled();

    // Reopening starts fresh from the persisted Build Command, not the discarded draft.
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    const reopened = await screen.findByRole("dialog", {
      name: "Verify Settings",
    });
    expect(within(reopened).getByLabelText("Build Command")).toHaveValue(
      "npm ci",
    );
    await user.keyboard("{Escape}");
    expect(
      screen.queryByRole("dialog", { name: "Verify Settings" }),
    ).not.toBeInTheDocument();
    expect(setRootDir).not.toHaveBeenCalled();
  });

  it("keeps Verify Settings open when setRootDir fails so the user can retry or cancel", async () => {
    setRootDir.mockResolvedValueOnce(false);
    const user = userEvent.setup();
    render(
      <BuildDeploySection
        serviceId="app"
        rootDir={null}
        runtime="node"
        buildCommand="npm ci"
        startCommand="node index.js"
        autoDeploy={false}
        preDeployCommand={null}
        showPreDeployCommand={false}
        showBuildCommand
        showStartCommand
      />,
    );

    await user.click(
      screen.getByRole("button", { name: "Edit Root Directory" }),
    );
    await user.type(
      screen.getByRole("textbox", { name: "Root Directory" }),
      "backend",
    );
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    const dialog = await screen.findByRole("dialog", {
      name: "Verify Settings",
    });
    await user.click(
      within(dialog).getByRole("button", { name: "Update Fields" }),
    );
    expect(setRootDir).toHaveBeenCalledTimes(1);
    expect(
      screen.getByRole("dialog", { name: "Verify Settings" }),
    ).toBeInTheDocument();
  });
});
