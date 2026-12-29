import {
  SUPPORTED_LANGUAGES,
  type SupportedLanguage,
} from "../../../common/preferences/preferences";
import { translator } from "../../../translations/__tests__/translator";
import { en } from "../../../translations/en";
import { deployFailure, type DeployReasonTemplate } from "../reason";

const { loadAppWith } = require("../../../../scripts/load-app");

const params = (values: Record<string, string>) =>
  Object.entries(values).map(([name, value]) => ({ name, value }));
const say = (
  language: SupportedLanguage,
  failureReason: string,
  failureReasonTemplate: DeployReasonTemplate | null,
) =>
  deployFailure({ failureReason, failureReasonTemplate }, translator(language));

const BIND =
  " If the crash is a port bind: the process must listen on $PORT (10000).";
const CRASH = `Container exited shortly after start and its instance has stopped (last exit code 3) — check the service logs for the crash output.${BIND}`;
const crash: DeployReasonTemplate = {
  code: "startup_crash_stopped",
  params: params({ code: "3", hint: BIND }),
  parts: [
    {
      code: "hint_crash_port_bind",
      params: params({ port: "10000" }),
      text: BIND,
    },
  ],
  remainder: "",
};
const GERMAN =
  "Der Container wurde kurz nach dem Start beendet und seine Instanz wurde gestoppt (letzter Exit-Code 3) — prüfe die Service-Logs auf die Ausgabe des Absturzes. Falls der Absturz an der Port-Bindung liegt: Der Prozess muss auf $PORT (10000) lauschen.";

describe("why a deploy failed", () => {
  it("reads in the chosen language, and in English as the server wrote it", () => {
    expect(say("en", CRASH, crash)).toBe(CRASH);
    expect(say("de", CRASH, crash)).toBe(GERMAN);
  });

  it("keeps the server's English for a reason without words here", () => {
    const text = "The deploy failed in a new way.";
    const future = { params: [], parts: [], remainder: "" };
    expect(say("de", text, null)).toBe(text);
    expect(say("de", text, { ...future, code: "future_reason" })).toBe(text);
    // A newer server's, without the exit code that the words here name.
    expect(say("de", text, { ...future, code: "pre_deploy_exited" })).toBe(
      text,
    );
  });

  it("keeps only the part of a hint without words here in English", () => {
    const unknown = { code: "hint_future", params: [], text: " Try harder." };
    expect(
      say("de", CRASH, {
        ...crash,
        parts: [...crash.parts, unknown],
        remainder: " This has no code.",
      }),
    ).toBe(`${GERMAN} Try harder. This has no code.`);
  });

  it("says nothing for a deploy that did not fail", () => {
    expect(deployFailure(null, translator("de"))).toBe(null);
    expect(say("de", "", null)).toBe(null);
  });
});

describe("the dashboard's words for a deploy's failure", () => {
  // en's entries have a description beside the message.
  const messages = (
    entries: Record<string, string | { message: string }>,
  ): [string, string][] =>
    Object.entries(entries).map(([key, entry]) => [
      key,
      typeof entry === "string" ? entry : entry.message,
    ]);

  // The dashboard's own code reads the catalog of the test that runs.
  let catalog = new Map<string, string>();
  loadAppWith({
    "@/i18n/init": { exists: (key: string) => catalog.has(key) },
  });
  const {
    deployReasonText,
    toDeployReasonTemplate,
  } = require("../../../../../dashboard/src/features/deploys/lib/deploy-reason");
  const t = (key: string, values: Record<string, string> = {}) =>
    catalog.get(key)?.replace(/\{(\w+)\}/g, (_, name) => values[name]);

  // Each value is another one, so a sentence that swaps two differs.
  const values = Object.fromEntries(
    Object.values(en.deploys.reasons)
      .flatMap((message) => [...message.matchAll(/%\{(\w+)\}/g)])
      .map(([, name]) => [name, `<${name}>`]),
  );

  for (const language of SUPPORTED_LANGUAGES)
    it(`are the app's in ${language}`, () => {
      catalog = new Map([
        ...messages(
          require(`../../../../../dashboard/src/common/locales/${language}.ts`)
            .default,
        ),
        ...messages(
          require(
            `../../../../../dashboard/src/features/deploys/locales/${language}.ts`,
          ).default,
        ),
      ]);
      const app = translator(language);
      const words = [...catalog.keys()]
        .filter((key) => key.startsWith("deploys.reasonParam."))
        .map((key) => key.split(".").slice(2));
      expect(words.length).toBeGreaterThan(2);
      for (const code of Object.keys(en.deploys.reasons))
        for (const [name, word] of words) {
          const reason: DeployReasonTemplate = {
            code,
            params: params({ ...values, [name]: word }),
            parts: crash.parts,
            remainder: " This has no code.",
          };
          const text = "No words.";
          const read = deployFailure(
            { failureReason: text, failureReasonTemplate: reason },
            app,
          );
          expect(read).not.toBe(text);
          expect(read).toBe(
            deployReasonText(t, text, toDeployReasonTemplate(reason)),
          );
        }
    });
});
