import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, renderHook } from "@testing-library/react";
import { toast } from "sonner";
import i18n from "@/i18n/init";
import { codedGraphQLError } from "@/test/mocks/apollo";
import { loadLanguagesBeforeAll } from "@/test/languages";
import { useAutomationOperations } from "../use-automation-operations";

vi.mock("sonner", () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

const mutations = vi.hoisted(() => ({
  pause: vi.fn(),
  resume: vi.fn(),
  runNow: vi.fn(),
  takeOver: vi.fn(),
  remove: vi.fn(),
  busy: false,
}));
vi.mock("@/features/agent-automations/hooks/use-agent-automation", () => ({
  useAutomationMutations: () => mutations,
}));

const paused = { id: "aut-1", name: "nightly", enabled: false };

async function resume() {
  const { result } = renderHook(() => useAutomationOperations());
  let done: boolean | undefined;
  await act(async () => {
    done = await result.current.toggle(paused);
  });
  expect(mutations.resume).toHaveBeenCalledWith("aut-1");
  return done;
}

// w3-routine/403: what is refused is the schedule, and the way on is to edit
// it. The API's sentence names `runAt`, which the dashboard shows nowhere.
describe("a refused Resume", () => {
  loadLanguagesBeforeAll(["de"]);
  beforeEach(() => vi.clearAllMocks());
  afterEach(() => i18n.changeLanguage("en"));

  const PAST = "AGENT_AUTOMATION_SCHEDULE_PAST";
  const ENDED =
    "nightly can't be resumed: its schedule has no run left before its end date. Edit it and choose a later end date, then resume it.";

  it.each([
    [
      "en",
      "nightly can't be resumed: the time it was set to run has passed. Edit it and choose another time, then resume it.",
    ],
    [
      "de",
      "nightly kann nicht fortgesetzt werden: Der Zeitpunkt für den Lauf ist vorbei. Bearbeite die Automatisierung, wähle einen anderen Zeitpunkt und setze sie dann fort.",
    ],
  ])(
    "says in %s that the time of a single run has passed",
    async (lang, says) => {
      await i18n.changeLanguage(lang);
      mutations.resume.mockRejectedValueOnce(
        codedGraphQLError(
          PAST,
          { field: "runAt" },
          "runAt must be in the future",
        ),
      );
      expect(await resume()).toBe(false);
      expect(toast.error).toHaveBeenCalledExactlyOnceWith(says);
    },
  );

  it.each([
    ["has ended", PAST, { field: "endsAt" }],
    ["has no future run", PAST, { field: "triggers" }],
    [
      "ends before its next run",
      "AGENT_AUTOMATION_SCHEDULE_INVALID",
      { field: "cron", reason: "ends_before_first_fire" },
    ],
  ])("says that a schedule that %s needs a later end", async (_, code, p) => {
    mutations.resume.mockRejectedValueOnce(codedGraphQLError(code, p));
    await resume();
    expect(toast.error).toHaveBeenCalledExactlyOnceWith(ENDED);
  });

  it("keeps the server's reason for any other refusal", async () => {
    mutations.resume.mockRejectedValueOnce(
      codedGraphQLError(
        "AGENT_SESSION_INPUT_INVALID",
        { field: "repo" },
        "the repository is gone",
      ),
    );
    await resume();
    expect(toast.error).toHaveBeenCalledExactlyOnceWith(
      "The repository is gone",
    );
  });
});
