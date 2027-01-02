import fs from "fs";
import { SUPPORTED_LANGUAGES } from "../../common/preferences/preferences";
import { en } from "../en";
import { CATALOGS } from "./translator";

// Every leaf as [dotted key, message].
function leaves(value: unknown, prefix = ""): [string, unknown][] {
  if (!value || typeof value !== "object") return [[prefix, value]];
  return Object.entries(value).flatMap(([key, child]) =>
    leaves(child, prefix ? `${prefix}.${key}` : key),
  );
}

const placeholders = (message: string) =>
  [...new Set(message.match(/%\{[A-Za-z0-9_]+\}/g) ?? [])].sort().join();

// One message of a dashboard catalog. `en.ts` holds `{ message, description }`,
// every other language the message alone.
function dashboardMessage(file: string, key: string): string {
  const [, message] =
    fs
      .readFileSync(file, "utf8")
      .match(new RegExp(`"${key}":\\s*(?:\\{\\s*message:\\s*)?"([^"]+)"`)) ??
    [];
  if (!message) throw new Error(`${file} has no ${key} message`);
  return message;
}

// "device" as each catalog writes it.
const DEVICE = {
  en: "device",
  zh: "设备",
  ko: "기기",
  ja: "デバイス",
  es: "dispositivo",
  pt: "dispositivo",
  ru: "устройств",
  de: "Gerät",
};

const english = new Map(leaves(en) as [string, string][]);

describe("translations", () => {
  it("has a catalog for every supported language", () => {
    expect(Object.keys(CATALOGS).sort()).toEqual(
      [...SUPPORTED_LANGUAGES].sort(),
    );
  });

  for (const language of SUPPORTED_LANGUAGES) {
    const catalog = CATALOGS[language];

    it(`keeps ${language} key-complete with English`, () => {
      expect(
        leaves(catalog)
          .map(([key]) => key)
          .sort(),
      ).toEqual([...english.keys()].sort());
    });

    it(`keeps every ${language} message non-empty with English's placeholders`, () => {
      const broken = leaves(catalog)
        .filter(
          ([key, message]) =>
            typeof message !== "string" ||
            message.trim() === "" ||
            placeholders(message) !== placeholders(english.get(key) ?? ""),
        )
        .map(([key]) => key);
      expect(broken).toEqual([]);
    });

    // i18n-js interpolates only %{name} (and {{name}}); a bare {name} renders
    // literally — "Updated {time}" shipped that way on session detail.
    it(`uses only %{name} placeholders in ${language}`, () => {
      const bare = leaves(catalog)
        .filter(
          ([, message]) =>
            typeof message === "string" &&
            /(^|[^%{])\{[A-Za-z0-9_]+\}/.test(message),
        )
        .map(([key]) => key);
      expect(bare).toEqual([]);
    });

    // The catalogs have no plural forms: "%{points} samples" reads "1 samples".
    // Chinese, Japanese and Korean words do not change with a number.
    if (!["zh", "ja", "ko"].includes(language))
      it(`never says a counted word after a count in ${language}`, () => {
        const counted = leaves(catalog)
          .filter(([, message]) =>
            /%\{(count|points)\} \p{L}/u.test(String(message)),
          )
          .map(([key]) => key);
        expect(counted).toEqual([]);
      });

    it(`calls a sleeping service what the dashboard does in ${language}`, () => {
      expect(catalog.vocabulary.status.hibernated).toBe(
        dashboardMessage(
          `../dashboard/src/features/services/locales/${language}.ts`,
          "services.statusSleeping",
        ),
      );
    });

    it(`counts the instances of a service that runs none as the dashboard does in ${language}`, () => {
      for (const key of ["instancesSuspended", "instancesSleeping"] as const)
        expect(catalog.service[key]).toBe(
          dashboardMessage(
            `../dashboard/src/features/services/locales/${language}.ts`,
            `services.${key}`,
          ).replace("{n}", "%{n}"),
        );
    });

    it(`says of a database that restarts, and of a store without a disk, what the dashboard does in ${language}`, () => {
      expect(catalog.vocabulary.status.config_restart).toBe(
        dashboardMessage(
          `../dashboard/src/features/databases/locales/${language}.ts`,
          "databases.statusRestarting",
        ),
      );
      expect(catalog.keyValueInsights.noDisk).toBe(
        dashboardMessage(
          `../dashboard/src/features/metrics/locales/${language}.ts`,
          "metrics.freeKeyValueNoDisk",
        ),
      );
    });

    it(`names the data center as the dashboard does in ${language}`, () => {
      const file = `../dashboard/src/common/locales/${language}.ts`;
      const { label, names } = catalog.dataCenter;
      expect(label).toBe(dashboardMessage(file, "common.dataCenterLabel"));
      expect(names.fsn1).toBe(dashboardMessage(file, "common.dataCenterFsn1"));
    });

    it(`calls a session's pull request, and the way to more sessions, what the dashboard does in ${language}`, () => {
      const file = `../dashboard/src/features/agent-sessions/locales/${language}.ts`;
      for (const [state, word] of Object.entries(catalog.vocabulary.prState))
        expect(word).toBe(
          dashboardMessage(file, `agentSessions.prState.${state}`),
        );
      expect(catalog.agentSessions.loadMore).toBe(
        dashboardMessage(file, "agentSessions.loadMore"),
      );
    });

    it(`says why an event happened in the dashboard's words in ${language}`, () => {
      const file = `../dashboard/src/features/services/locales/${language}.ts`;
      for (const [key, message] of leaves(catalog.events.reasons))
        expect(message).toBe(
          dashboardMessage(file, `services.eventsReason.${key}`).replace(
            /\{/g,
            "%{",
          ),
        );
    });

    it(`calls a cron run in progress, and a canceled one, what the dashboard does in ${language}`, () => {
      const file = `../dashboard/src/features/services/locales/${language}.ts`;
      const { inProgress, canceled } = catalog.cron.status;
      expect(inProgress).toBe(
        dashboardMessage(file, "services.cronRunStatusInProgress"),
      );
      expect(canceled).toBe(
        dashboardMessage(file, "services.cronRunStatusCanceled"),
      );
    });

    // The server sends one reason whether a first deploy runs or has failed.
    it(`says why a service without a live deploy cannot restart as the dashboard does in ${language}`, () => {
      expect(catalog.resourceActions.blocked.noRunningInstance).toBe(
        dashboardMessage(
          `../dashboard/src/features/capabilities/locales/${language}.ts`,
          "capabilities.blockedNoRunningInstance",
        ),
      );
    });

    it(`names the dashboard's own page for a sign-out the server missed in ${language}`, () => {
      const notice = catalog.auth.signOutUnconfirmed;
      expect(notice).toContain(
        dashboardMessage(
          `../dashboard/src/features/auth/locales/${language}.ts`,
          "auth.settingsTitle",
        ),
      );
      expect(notice).toContain(
        dashboardMessage(
          `../dashboard/src/features/connected-agents/locales/${language}.ts`,
          "connectedAgents.title",
        ),
      );
    });

    // The server keeps them, for every phone of the account.
    it(`does not say that alerts belong to one phone in ${language}`, () => {
      const { body, empty } = catalog.notifications;
      expect(`${body} ${empty}`).not.toContain(DEVICE[language]);
    });

    // Status shows the two side by side: "Current · Updated 10:42".
    it(`says that data is current in another word than when it was updated in ${language}`, () => {
      const { current } = catalog.freshness;
      expect(catalog.resources.updatedAt.split(" ")).not.toContain(current);
      expect(catalog.postgresInsights.state.current).toBe(current);
    });

    // `not_suspended` is also the answer for a service that failed, sleeps or
    // is still deploying.
    it(`does not call a resource running because it is not suspended in ${language}`, () => {
      const reason = catalog.resourceActions.blocked.notSuspended.toLowerCase();
      const running = leaves(catalog).filter(
        ([key, word]) =>
          key.endsWith(".running") &&
          reason.includes(String(word).toLowerCase()),
      );
      expect(running).toEqual([]);
    });
  }
});
