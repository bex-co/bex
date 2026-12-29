import fs from "fs";
import path from "path";
import { RESOURCE_PRECONDITIONS } from "../features/capabilities/resource-actions";
import { sessionPhaseView } from "../features/agent-sessions/lifecycle";
import { knownEventType } from "../features/events/timeline";
import { notificationEvents } from "../features/notifications/deep-link";
import { SUPPORTED_LANGUAGES } from "../common/preferences/preferences";
import { knownMeter, knownUsageSource } from "../features/usage/usage-glance";
import { humanizeToken } from "../common/format-util";
import { translatedToken } from "../common/vocabulary";
import { en } from "../translations/en";
import { knownStatus } from "../features/resources/resource-groups";

// The server's vocabularies, read from the Go source. The app shows an unknown
// value under a generic label instead of failing, so nothing else notices when
// the server gains one. A restated list here would only move the drift.
const LEGO = path.resolve(process.cwd(), "../lego");
const read = (file: string) => fs.readFileSync(path.join(LEGO, file), "utf8");

/** Every `<prefix>Name [Type] = "value"` constant in one Go file. */
function constants(source: string, prefix: string): Map<string, string> {
  const pattern = new RegExp(
    `^\\s*(?:const\\s+)?(${prefix}[A-Za-z0-9_]*)(?:\\s+[A-Za-z]+)?\\s*=\\s*"([^"]*)"`,
    "gm",
  );
  return new Map(
    [...source.matchAll(pattern)].map(([, name, value]) => [name, value]),
  );
}

/** The body of a Go composite literal that starts at `anchor`. */
function block(source: string, anchor: string): string {
  const start = source.indexOf(anchor);
  if (start === -1) throw new Error(`Go source no longer has "${anchor}"`);
  return source.slice(start, source.indexOf("\n}", start));
}

/** Values the app does not know. Too few parsed values means the Go source
 * moved: fix the parser, not the count. */
function missing(
  values: Iterable<string>,
  atLeast: number,
  known: (value: string) => boolean,
): string[] {
  const all = [...values];
  if (all.length < atLeast)
    throw new Error(`parsed only ${all.length} values from the Go source`);
  return all.filter((value) => !known(value));
}

const store = read("backend/internal/store/store.go");

describe("backend vocabulary", () => {
  it("names every event a service feed can return", () => {
    const events = read("backend/internal/events/service.go");
    const vocab = constants(
      read("backend/internal/eventvocab/datastore.go"),
      "Type",
    );
    const types = constants(events, "Type");
    // Aliases of the datastore vocabulary reach a service feed only through
    // eventTypes; the rest are about a database or a Key Value.
    const serviceVerbs = block(events, "eventTypes = map[string]string");
    for (const [, name, target] of events.matchAll(
      /^\s*(Type\w*)\s*=\s*eventvocab\.(Type\w*)/gm,
    )) {
      const value = vocab.get(target);
      if (value && new RegExp(`\\b${name}\\b`).test(serviceVerbs))
        types.set(name, value);
    }
    expect(missing(types.values(), 40, knownEventType)).toEqual([]);
  });

  it("gives every resource and deploy status a tone and a translation", () => {
    const known = (status: string) =>
      knownStatus(status) && translatedToken("status", status);
    const phases = constants(read("types/v1alpha1/app_types.go"), "Phase");
    const datastores = constants(
      read("backend/internal/core/datastore_status.go"),
      "Datastore",
    );
    const deploys = constants(store, "Deploy");
    const preDeploys = constants(store, "PreDeploy");
    expect(missing(phases.values(), 7, known)).toEqual([]);
    expect(missing(datastores.values(), 5, known)).toEqual([]);
    expect(missing(deploys.values(), 11, known)).toEqual([]);
    expect(missing(preDeploys.values(), 4, known)).toEqual([]);
    // The app's own: a suspended resource, whatever its phase.
    expect(known("suspended")).toBe(true);
  });

  it("translates every service type and words every event reason", () => {
    const types = constants(
      read("types/v1alpha1/app_types.go"),
      "Type(?:WebService|PrivateService|BackgroundWorker|CronJob|StaticSite|BuildSource)",
    );
    const reasons = constants(
      read("backend/internal/store/event_facts.go"),
      "EventReason",
    );
    expect(
      missing(types.values(), 6, (type) =>
        translatedToken("serviceType", type),
      ),
    ).toEqual([]);
    expect(
      missing(reasons.values(), 13, (reason) =>
        Object.hasOwn(en.events.reasons, reason),
      ),
    ).toEqual([]);
  });

  it("words every reason why a deploy failed", () => {
    // The rest say why a deploy was canceled, which the app does not show.
    const reasons = constants(
      read("types/v1alpha1/deploy_reasons.go"),
      "DeployReason(?!Canceled|Superseded|Restart|DeployWait)",
    );
    expect(
      missing(reasons.values(), 100, (reason) =>
        Object.hasOwn(en.deploys.reasons, reason),
      ),
    ).toEqual([]);
  });

  it("words the session failures whose cause is a member's access", () => {
    const codes = constants(
      read("backend/internal/agentsessions/lineage.go"),
      "StarterLostAccessCode",
    );
    expect([...codes.values()]).toEqual(
      Object.keys(en.agentSessions.detail.failureReasons),
    );
  });

  it("keeps English words the readable form of the token", () => {
    for (const words of Object.values(en.vocabulary))
      for (const [token, word] of Object.entries(words))
        // The dashboard's words: translations.test.ts holds them.
        if (token !== "hibernated" && token !== "config_restart")
          expect(word).toBe(humanizeToken(token));
  });

  it("names every usage meter", () => {
    const kinds = fs
      .readdirSync(path.join(LEGO, "backend/internal/store"))
      .filter((file) => file.endsWith(".go") && !file.endsWith("_test.go"))
      .flatMap((file) => [
        ...constants(
          read(`backend/internal/store/${file}`),
          "UsageKind",
        ).values(),
      ]);
    expect(missing(kinds, 21, knownMeter)).toEqual([]);
  });

  it("names every usage source", () => {
    // The rest of the prefix is a source's health, which no client is sent.
    const sources = constants(
      read("backend/internal/store/usage.go"),
      "UsageSource(?!Healthy|Degraded|Unavailable)",
    );
    // The bandwidth meter records the egress query's own source names.
    const egress = [
      ...read("backend/internal/egressquery/query.go").matchAll(
        /^\s*\w+\s+Source\s*=\s*"([^"]*)"/gm,
      ),
    ].map(([, value]) => value);
    expect(missing(sources.values(), 10, knownUsageSource)).toEqual([]);
    expect(missing(egress, 5, knownUsageSource)).toEqual([]);
  });

  it("explains every action precondition", () => {
    const preconditions = constants(
      read("backend/internal/core/decision.go"),
      "Precond",
    );
    const known = new Set<string>(RESOURCE_PRECONDITIONS);
    expect(
      missing(preconditions.values(), 14, (value) => known.has(value)),
    ).toEqual([]);
  });

  it("names every agent session phase", () => {
    const phases = constants(
      read("backend/internal/agentsessions/models.go"),
      "Phase",
    );
    const unknown = sessionPhaseView("future_phase").labelKey;
    expect(
      missing(
        phases.values(),
        8,
        (value) => sessionPhaseView(value).labelKey !== unknown,
      ),
    ).toEqual([]);
  });

  it("translates every pull request state", () => {
    const states = constants(
      read("backend/internal/store/agentsession_pr_state.go"),
      "PRState",
    );
    expect(
      missing(states.values(), 3, (state) => translatedToken("prState", state)),
    ).toEqual([]);
  });

  it("opens every push notification the server sends", () => {
    const rules = block(
      read("backend/internal/store/push_deliveries.go"),
      "pushEventRules = ",
    );
    const vocab = constants(
      read("backend/internal/eventvocab/datastore.go"),
      "Type",
    );
    const facts = new Map(
      fs
        .readdirSync(path.join(LEGO, "backend/internal/store"))
        .filter((file) => file.endsWith(".go") && !file.endsWith("_test.go"))
        .flatMap((file) => {
          const source = read(`backend/internal/store/${file}`);
          return [
            ...constants(source, "EventFact"),
            ...[
              ...source.matchAll(
                /^\s*(DatastoreFact\w*)\s+\w+\s*=\s*eventvocab\.(Type\w*)/gm,
              ),
            ].map(([, name, target]): [string, string] => [
              name,
              vocab.get(target) ?? target,
            ]),
          ];
        }),
    );
    const events = [
      ...[...rules.matchAll(/^\s*"([a-z_]+)":/gm)].map(([, value]) => value),
      ...[...rules.matchAll(/^\s*string\((\w+)\):/gm)].map(
        ([, name]) => facts.get(name) ?? name,
      ),
    ];
    const known = new Set<string>(notificationEvents);
    expect(missing(events, 19, (value) => known.has(value))).toEqual([]);
  });

  // The server writes an alert's title and body in the language the app names.
  it("has every push notification's texts in each of the app's languages", () => {
    const texts: Record<
      string,
      Record<string, { title?: string; body?: string }>
    > = JSON.parse(read("backend/internal/notifications/alert_texts.json"));
    // An event can have more texts than its own, such as server_failed_evicted.
    const untold = Object.entries(texts).flatMap(([key, words]) =>
      SUPPORTED_LANGUAGES.filter(
        (language) => !words[language]?.title || !words[language]?.body,
      ).map((language) => `${key} in ${language}`),
    );
    expect(untold).toEqual([]);
    // Nothing sends agent_needs_decision (unsentPushEvents in push_worker.go).
    expect(notificationEvents.filter((event) => !(event in texts))).toEqual([
      "agent_needs_decision",
    ]);
  });
});
