import { Kind, type DocumentNode } from "graphql";
import ts from "typescript";
import { describe, expect, it } from "vitest";
import * as definitions from "@/graphql/definitions";
import {
  isKeptAnswer,
  localConstants,
  optionProperties,
  parseSource,
  queryPolls,
  readSources,
} from "@/test/source-tree";

/**
 * One failed poll never blanks what a page has loaded (w39/m1). Under
 * `errorPolicy: "all"` a failed refresh leaves a query's `data` empty, and a
 * GraphQL null is written to the cache, where every other reader of that field
 * takes it for a missing resource.
 *
 * This guard reads every source file's syntax tree. Each polling `useQuery` is
 * `useKeptAnswer(useQuery(…))` and leaves `errorPolicy` at "none". A query
 * that keeps its answer another way, or must not keep it, goes on EXEMPT with
 * the reason. It also refuses "all" on any mounted read of a field the detail
 * pages read by id, polled or not.
 */
const EXEMPT: Record<string, string> = {
  "features/logs/hooks/use-build-log-window.ts LogsDocument":
    "a failed read replaces the log lines on purpose, as Render's does (w4/830)",
  "features/metrics/hooks/use-metrics.ts MetricsDocument":
    "a live window's bounds move the variables, so the chart must keep its series across queries (w39/m2)",
  "features/metrics/hooks/use-datastore-metrics.ts DatastoreMetricsDocument":
    "as use-metrics.ts (w39/m2)",
  "features/services/hooks/use-service-instances.ts ServiceInstancesDocument":
    "keeps its list with useLastAnswer",
  "features/metrics/hooks/use-metrics-filter-values.ts MetricsFiltersDocument":
    "keeps its values with useLastAnswer, across the window's moving variables",
  "features/logs/hooks/use-log-label-values.ts LogLabelValuesDocument":
    "keeps its values with useLastAnswer, across the window's moving variables",
  "features/team/hooks/use-team.ts WorkspaceMembersDocument":
    "keeps its members with useLastAnswer: its seat count can fail alone",
  "features/deploys/hooks/use-deploy.ts DeployDocument":
    "keeps the deploy with previousData and shows its own notice",
  "features/deploys/hooks/use-deploy-scaling.ts DeployInstancesDocument":
    "keeps its count with previousData",
  "features/projects/hooks/use-first-resource.ts FirstServiceCreationCompletedDocument":
    "draws nothing itself, and Apollo keeps its answer under the default policy",
  "features/projects/hooks/use-first-resource.ts ProjectsDocument":
    "draws nothing itself, and a failed read hides the first-resource row on purpose",
  ...Object.fromEntries(
    [
      "SandboxGroupSandboxesPageDocument",
      "SandboxDetailsDocument",
      "SandboxEventsDocument",
      "SandboxSnapshotsForGroupDocument",
      "SandboxBuildSourcesDocument",
    ].map((document) => [
      `features/sandbox-group-pages/hooks/use-group-pages.ts ${document}`,
      "keeps its answer with previousData",
    ]),
  ),
};

/** The by-id root fields the seven detail pages read. */
const DETAIL_FIELDS = new Set([
  "server",
  "database",
  "keyValue",
  "blueprint",
  "webhookEndpoint",
  "envGroup",
  "agentSession",
]);

/** Whether the named document reads one of DETAIL_FIELDS. */
function readsDetailField(name: string): boolean {
  const document = (definitions as Record<string, unknown>)[name] as
    DocumentNode | undefined;
  return Boolean(
    document?.definitions.some(
      (definition) =>
        definition.kind === Kind.OPERATION_DEFINITION &&
        definition.selectionSet.selections.some(
          (field) =>
            field.kind === Kind.FIELD && DETAIL_FIELDS.has(field.name.value),
        ),
    ),
  );
}

/** Each `useQuery` in one file that breaks the rule, as `path Document: why`. */
function unprotected(
  path: string,
  text: string,
  used = new Set<string>(),
): string[] {
  if (!text.includes("useQuery(")) return [];
  const source = parseSource(path, text);
  const locals = localConstants(source);
  const offenders: string[] = [];
  const visit = (node: ts.Node) => {
    if (
      ts.isCallExpression(node) &&
      ts.isIdentifier(node.expression) &&
      node.expression.text === "useQuery"
    ) {
      const document = node.arguments[0]?.getText(source) ?? "?";
      const options = optionProperties(node.arguments[1], locals);
      const policy = options.get("errorPolicy")?.getText(source) ?? '"none"';
      const key = `${path} ${document}`;
      if (queryPolls(node, options, source)) {
        if (key in EXEMPT) used.add(key);
        else if (!isKeptAnswer(node.parent)) {
          offenders.push(`${key}: polls outside useKeptAnswer`);
        } else if (policy !== '"none"') {
          offenders.push(`${key}: polls with errorPolicy ${policy}`);
        }
      }
      if (policy === '"all"' && readsDetailField(document)) {
        offenders.push(`${key}: can cache a null over a detail page's field`);
      }
    }
    ts.forEachChild(node, visit);
  };
  visit(source);
  return offenders;
}

describe("a failed poll never blanks a loaded page (w39/m1)", () => {
  it("has no unprotected polling query, and no exemption left unused", () => {
    const sources = readSources();
    expect(sources.size).toBeGreaterThan(300);
    const used = new Set<string>();
    const offenders = [...sources].flatMap(([path, text]) =>
      unprotected(path, text, used),
    );
    expect(offenders).toEqual([]);
    expect(Object.keys(EXEMPT).filter((key) => !used.has(key))).toEqual([]);
  });

  describe("the guard itself", () => {
    const check = (text: string) =>
      unprotected("features/x/hooks/use-x.ts", text);

    it("names a polling query outside useKeptAnswer, however it polls", () => {
      const expected = [
        "features/x/hooks/use-x.ts XDocument: polls outside useKeptAnswer",
      ];
      expect(check(`useQuery(XDocument, { pollInterval: 25_000 });`)).toEqual(
        expected,
      );
      expect(
        check(`const { data, startPolling } = useQuery(XDocument, {});`),
      ).toEqual(expected);
    });

    it('names a kept query that still asks for "all"', () => {
      expect(
        check(`
          const { startPolling } = useKeptAnswer(
            useQuery(XDocument, { errorPolicy: "all" }),
          );
        `),
      ).toEqual([
        'features/x/hooks/use-x.ts XDocument: polls with errorPolicy "all"',
      ]);
    });

    it("accepts a kept query and one that does not poll", () => {
      expect(
        check(`
          useKeptAnswer(useQuery(XDocument, { pollInterval, errorPolicy: "none" }));
          useQuery(YDocument, { errorPolicy: "all" });
        `),
      ).toEqual([]);
    });

    it('names an unpolled "all" read of a detail page\'s field', () => {
      expect(
        check(`useQuery(DatabaseStorageDocument, { errorPolicy: "all" });`),
      ).toHaveLength(1);
    });
  });
});
