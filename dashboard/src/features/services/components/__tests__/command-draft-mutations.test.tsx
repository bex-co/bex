import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  SetBuildCommandDocument,
  SetPreDeployCommandDocument,
  SetStartCommandDocument,
  UpdateCronJobDocument,
} from "@/graphql/definitions";
import { BuildSection } from "@/features/services/components/build-deploy-section";
import { CronDeploySection } from "@/features/services/components/cron-deploy-section";
import { DeployCard } from "@/features/services/components/deploy-card";

// Command editors at the mutation boundary: real sections and hooks, with only
// Apollo's useMutation faked (w8/m68).
const ESCAPED_SPACE = "printf '%s' tail\\ ";
const BLANK = " \t ";

const mutate = vi.fn(
  async (_document: unknown, _options: { variables: object }) => ({
    data: {},
  }),
);
// The cron save's post-commit refresh settles in-flight Server reads, then
// re-reads by id; with no watchers here both resolve empty.
const apolloClient = {
  refetchQueries: vi.fn(() =>
    Object.assign(Promise.resolve([]), { results: [] }),
  ),
  query: vi.fn(async () => ({})),
};
vi.mock("@apollo/client/react", () => ({
  useMutation: (document: unknown) => [
    (options: { variables: object }) => mutate(document, options),
    { loading: false },
  ],
  useApolloClient: () => apolloClient,
}));

vi.mock("sonner", () => ({
  toast: { success: vi.fn(), error: vi.fn(), warning: vi.fn() },
}));

// The Deploy card embeds the Deploy Hook rows, which read their own query.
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
  mutate.mockClear();
  apolloClient.refetchQueries.mockClear();
  apolloClient.query.mockClear();
});

type User = ReturnType<typeof userEvent.setup>;

/** The variables of the one call `document`'s mutation received. */
async function sentVariables(document: unknown) {
  await waitFor(() =>
    expect(mutate.mock.calls.some(([doc]) => doc === document)).toBe(true),
  );
  const calls = mutate.mock.calls.filter(([doc]) => doc === document);
  expect(calls).toHaveLength(1);
  return calls[0][1].variables;
}

/** Open a row for editing and replace its draft with `text`, pasted as is. */
async function editTo(user: User, edit: string, field: string, text: string) {
  await user.click(screen.getByRole("button", { name: edit }));
  const input = screen.getByRole("textbox", { name: field });
  await user.clear(input);
  if (text !== "") await user.paste(text);
  // The input itself holds the exact bytes, so any change is the row's.
  expect(input).toHaveValue(text);
}

/**
 * Save the row, through its confirm dialog when it has one; with
 * `expectedTitle`, the dialog must be open and titled exactly that.
 */
async function save(user: User, expectedTitle?: string) {
  await user.click(screen.getByRole("button", { name: "Save changes" }));
  const dialog = expectedTitle
    ? screen.getByRole("alertdialog")
    : screen.queryByRole("alertdialog");
  if (!dialog) return;
  if (expectedTitle) {
    expect(within(dialog).getByText(expectedTitle)).toBeInTheDocument();
  }
  await user.click(
    within(dialog).getByRole("button", { name: "Save changes" }),
  );
}

// A static site's row: only there may the Build Command be cleared, as in
// Render's Settings (w6/m782; build-deploy-section.test.tsx has the others).
function renderBuildCommand(buildCommand: string | null) {
  render(
    <BuildSection
      serviceId="app"
      rootDir={null}
      buildCommand={buildCommand}
      showBuildCommand
      staticSite
    />,
  );
}

function renderDeployCard(
  commandKind: "start" | "docker" | "image",
  {
    command = null,
    preDeployCommand = null,
  }: { command?: string | null; preDeployCommand?: string | null },
) {
  render(
    <DeployCard
      serviceId="app"
      commandKind={commandKind}
      command={command}
      preDeployCommand={preDeployCommand}
      showPreDeployCommand
      showCommand
    />,
  );
}

function renderCron({
  command = null,
  runtime = null,
  repo = null,
  startCommand = null,
}: {
  command?: string | null;
  runtime?: string | null;
  repo?: string | null;
  startCommand?: string | null;
}) {
  render(
    <CronDeploySection
      serviceId="nightly"
      schedule="0 6 * * *"
      command={command}
      runtime={runtime}
      builder={null}
      repo={repo}
      startCommand={startCommand}
    />,
  );
}

const setter = (command: string) => ({ id: "app", command });

const ROWS = [
  {
    name: "Build Command",
    edit: "Edit build command",
    field: "Build Command",
    document: SetBuildCommandDocument,
    renderRow: renderBuildCommand,
    sent: setter,
    clearTitle: "Remove the Build Command?",
  },
  {
    name: "Pre-Deploy Command",
    edit: "Edit Pre-Deploy Command",
    field: "Pre-Deploy Command",
    document: SetPreDeployCommandDocument,
    renderRow: (preDeployCommand: string | null) =>
      renderDeployCard("start", { preDeployCommand }),
    sent: setter,
    clearTitle: "Change the Pre-Deploy Command to no Pre-Deploy Command?",
  },
  {
    name: "Start Command",
    edit: "Edit Start Command",
    field: "Start Command",
    document: SetStartCommandDocument,
    renderRow: (command: string | null) =>
      renderDeployCard("start", { command }),
    sent: setter,
    clearTitle: "Change the Start Command to the default command?",
  },
  {
    name: "Dockerfile Docker Command",
    edit: "Edit Docker Command",
    field: "Docker Command",
    document: SetStartCommandDocument,
    renderRow: (command: string | null) =>
      renderDeployCard("docker", { command }),
    sent: setter,
    clearTitle: "Change the Docker Command to the default command?",
  },
  {
    name: "Existing Image Docker Command",
    edit: "Edit Docker Command",
    field: "Docker Command",
    document: SetStartCommandDocument,
    renderRow: (command: string | null) =>
      renderDeployCard("image", { command }),
    sent: setter,
    clearTitle: "Change the Docker Command to the default command?",
  },
  {
    name: "cron Docker Command",
    edit: "Edit Docker Command",
    field: "Docker Command",
    document: UpdateCronJobDocument,
    renderRow: (command: string | null) => renderCron({ command }),
    // The Command row carries the persisted schedule.
    sent: (command: string) => ({
      id: "nightly",
      schedule: "0 6 * * *",
      command,
    }),
    cron: true,
  },
  {
    name: "native cron Command (w8/m69)",
    edit: "Edit command",
    field: "Command",
    document: SetStartCommandDocument,
    renderRow: (startCommand: string | null) =>
      renderCron({
        runtime: "node",
        repo: "https://github.com/acme/jobs",
        startCommand,
      }),
    sent: (command: string) => ({ id: "nightly", command }),
    cron: true,
  },
];

describe.each(ROWS)("$name", ({ edit, field, document, renderRow, sent }) => {
  it("sends a command ending in an escaped space verbatim", async () => {
    const user = userEvent.setup();
    renderRow("node old.js");
    await editTo(user, edit, field, ESCAPED_SPACE);
    await save(user);
    expect(await sentVariables(document)).toEqual(sent(ESCAPED_SPACE));
  });

  it("opens a stored command ending in an escaped space clean", async () => {
    const user = userEvent.setup();
    renderRow(ESCAPED_SPACE);
    await user.click(screen.getByRole("button", { name: edit }));
    // Trimming the untouched draft made it differ from the saved command,
    // so Save offered to rewrite it without its final escaped character.
    expect(screen.getByRole("button", { name: "Save changes" })).toBeDisabled();
  });

  // An <input> drops line breaks from its value, so one character typed here
  // saved `cd app⏎npm start` as `cd appnpm start` (w3-routine/304).
  it("keeps a stored command's line breaks when one character is edited", async () => {
    const user = userEvent.setup();
    renderRow("cd app\nnpm start");
    await user.click(screen.getByRole("button", { name: edit }));
    const input = screen.getByRole("textbox", { name: field });
    expect(input).toHaveValue("cd app\nnpm start");
    await user.type(input, "s");
    await save(user);
    expect(await sentVariables(document)).toEqual(sent("cd app\nnpm starts"));
  });

  it("offers no save for a whitespace-only draft over an unset command", async () => {
    const user = userEvent.setup();
    renderRow(null);
    await editTo(user, edit, field, BLANK);
    expect(screen.getByRole("button", { name: "Save changes" })).toBeDisabled();
    expect(mutate).not.toHaveBeenCalled();
  });
});

// cron-deploy-section.test.tsx owns the cron rows' whitespace-only drafts: a
// container cron's clears its override, a native cron's is refused.
it.each(ROWS.filter((row) => !row.cron))(
  "$name clears on a whitespace-only draft, like an empty one",
  async ({ edit, field, document, renderRow, sent, clearTitle }) => {
    const user = userEvent.setup();
    renderRow("node old.js");
    await editTo(user, edit, field, BLANK);
    await save(user, clearTitle);
    expect(await sentVariables(document)).toEqual(sent(""));
  },
);

describe("native cron at the mutation boundary (w8/m69)", () => {
  const BASH = "[[ 1 = 1 ]] && printf ok";

  it("saves a Bash command through setStartCommand, never updateCronJob", async () => {
    const user = userEvent.setup();
    renderCron({
      command: "node override.js",
      runtime: "node",
      repo: "https://github.com/acme/jobs",
      startCommand: "npm start",
    });
    await editTo(user, "Edit command", "Command", BASH);
    await save(user);
    expect(await sentVariables(SetStartCommandDocument)).toEqual({
      id: "nightly",
      command: BASH,
    });
    expect(
      mutate.mock.calls.some(([doc]) => doc === UpdateCronJobDocument),
    ).toBe(false);
    // Published like every cron save: the by-id re-read (w4/276).
    await waitFor(() =>
      expect(apolloClient.query).toHaveBeenCalledWith(
        expect.objectContaining({ variables: { id: "nightly" } }),
      ),
    );
  });

  it("reschedules without an override as command null", async () => {
    const user = userEvent.setup();
    renderCron({
      runtime: "node",
      repo: "https://github.com/acme/jobs",
      startCommand: BASH,
    });
    await editTo(user, "Edit schedule", "Schedule", "0 8 * * 1");
    await save(user);
    expect(await sentVariables(UpdateCronJobDocument)).toEqual({
      id: "nightly",
      schedule: "0 8 * * 1",
      command: null,
    });
  });
});
