import { readFileSync, readdirSync } from "node:fs";
import { join } from "node:path";
import ts from "typescript";
import { describe, expect, it } from "vitest";
import { apolloDefaultOptions } from "@/common/apollo/default-options";
import { skipPollWhenHidden } from "@/common/lib/polling";

/**
 * A hidden tab polls nothing (w9/m62, w36/m1148). A backgrounded dashboard
 * kept firing GraphQL reads from pollers that missed the gate: `startPolling`
 * and the hooks that wrap it (`useConvergingPoll`, `useBuildPolling`,
 * `useSettlingPoll`) as well as `pollInterval`, and raw `setInterval` ticks
 * that move a query's variables (a metrics window's start and end).
 *
 * This guard reads every source file's syntax tree. Each `useQuery` that polls
 * (a non-zero `pollInterval`, or a result whose `startPolling` the file uses)
 * passes `skipPollAttempt: skipPollWhenHidden`, directly or through a
 * file-local options object it spreads. Each `setInterval` tick checks
 * `skipPollWhenHidden()` or `document.hidden`/`document.visibilityState`.
 * Anything else goes on ALLOWED with the reason. The Apollo default covers a
 * query this misses, and the guard pins it too.
 */
const SRC_DIR = join(import.meta.dirname, "../../..");

const ALLOWED: Record<string, string> = {};

const HIDDEN_CHECK =
  /\bskipPollWhenHidden\(\)|\bdocument\.hidden\b|\bdocument\.visibilityState\b/;

type Locals = Map<string, ts.Expression>;

/** Every `const name = <initializer>` in the file, at any depth. */
function localConstants(source: ts.SourceFile): Locals {
  const locals: Locals = new Map();
  const visit = (node: ts.Node) => {
    if (
      ts.isVariableDeclaration(node) &&
      ts.isIdentifier(node.name) &&
      node.initializer
    ) {
      locals.set(node.name.text, node.initializer);
    }
    ts.forEachChild(node, visit);
  };
  visit(source);
  return locals;
}

function unwrap(node: ts.Expression): ts.Expression {
  let current = node;
  while (
    ts.isParenthesizedExpression(current) ||
    ts.isAsExpression(current) ||
    ts.isSatisfiesExpression(current)
  ) {
    current = current.expression;
  }
  return current;
}

/** An options object's properties, following spreads of file-local objects. */
function optionProperties(
  node: ts.Expression | undefined,
  locals: Locals,
  seen = new Set<string>(),
): Map<string, ts.Expression> {
  const properties = new Map<string, ts.Expression>();
  if (!node) return properties;
  const expression = unwrap(node);
  if (ts.isIdentifier(expression)) {
    const initializer = locals.get(expression.text);
    if (!initializer || seen.has(expression.text)) return properties;
    seen.add(expression.text);
    return optionProperties(initializer, locals, seen);
  }
  if (!ts.isObjectLiteralExpression(expression)) return properties;
  for (const property of expression.properties) {
    if (ts.isSpreadAssignment(property)) {
      for (const [name, value] of optionProperties(
        property.expression,
        locals,
        seen,
      )) {
        properties.set(name, value);
      }
    } else if (
      ts.isPropertyAssignment(property) &&
      (ts.isIdentifier(property.name) || ts.isStringLiteral(property.name))
    ) {
      properties.set(property.name.text, property.initializer);
    } else if (ts.isShorthandPropertyAssignment(property)) {
      properties.set(property.name.text, property.name);
    }
  }
  return properties;
}

/** The function a node is declared in, else the file: a binding's scope. */
function enclosingScope(node: ts.Node): ts.Node {
  let current = node.parent;
  while (current && !ts.isFunctionLike(current) && !ts.isSourceFile(current)) {
    current = current.parent;
  }
  return current ?? node.getSourceFile();
}

/** Whether its scope starts polling on this `useQuery` call's result. */
function startsPolling(call: ts.CallExpression, source: ts.SourceFile) {
  const declaration = call.parent;
  if (!ts.isVariableDeclaration(declaration)) return false;
  const binding = declaration.name;
  if (ts.isObjectBindingPattern(binding)) {
    return binding.elements.some(
      (element) =>
        (element.propertyName ?? element.name).getText(source) ===
        "startPolling",
    );
  }
  if (!ts.isIdentifier(binding)) return false;
  const name = binding.text;
  let found = false;
  const visit = (node: ts.Node) => {
    if (
      ts.isPropertyAccessExpression(node) &&
      ts.isIdentifier(node.expression) &&
      node.expression.text === name &&
      node.name.text === "startPolling"
    ) {
      found = true;
    }
    if (!found) ts.forEachChild(node, visit);
  };
  visit(enclosingScope(declaration));
  return found;
}

function isSetInterval(call: ts.CallExpression): boolean {
  const callee = call.expression;
  if (ts.isIdentifier(callee)) return callee.text === "setInterval";
  return (
    ts.isPropertyAccessExpression(callee) &&
    callee.name.text === "setInterval" &&
    ts.isIdentifier(callee.expression) &&
    ["window", "globalThis"].includes(callee.expression.text)
  );
}

/** The text of the function a `setInterval` runs, resolving a local name. */
function tickText(
  tick: ts.Expression | undefined,
  source: ts.SourceFile,
  locals: Locals,
): string {
  if (!tick) return "";
  if (ts.isIdentifier(tick)) {
    const local = locals.get(tick.text);
    if (local) return local.getText(source);
    let text = "";
    const visit = (node: ts.Node) => {
      if (ts.isFunctionDeclaration(node) && node.name?.text === tick.text) {
        text = node.getText(source);
      }
      if (!text) ts.forEachChild(node, visit);
    };
    visit(source);
    return text;
  }
  return tick.getText(source);
}

/** Each poller in one file that a hidden tab would still run, as `path:line what`. */
function ungatedPollers(path: string, text: string): string[] {
  // Most files (the locale catalogs above all) poll nothing: skip parsing them.
  if (!text.includes("useQuery") && !text.includes("setInterval")) return [];
  const source = ts.createSourceFile(
    path,
    text,
    ts.ScriptTarget.Latest,
    true,
    path.endsWith(".tsx") ? ts.ScriptKind.TSX : ts.ScriptKind.TS,
  );
  const locals = localConstants(source);
  const offenders: string[] = [];
  const report = (node: ts.Node, what: string) => {
    if (`${path}: ${what}` in ALLOWED) return;
    const { line } = source.getLineAndCharacterOfPosition(node.getStart());
    offenders.push(`${path}:${line + 1} ${what}`);
  };
  const visit = (node: ts.Node) => {
    if (ts.isCallExpression(node)) {
      if (
        ts.isIdentifier(node.expression) &&
        node.expression.text === "useQuery"
      ) {
        const options = optionProperties(node.arguments[1], locals);
        const interval = options.get("pollInterval");
        const pollsByInterval =
          interval !== undefined &&
          !(ts.isNumericLiteral(interval) && Number(interval.text) === 0);
        const polls = pollsByInterval || startsPolling(node, source);
        const gate = options.get("skipPollAttempt");
        const gated =
          gate !== undefined &&
          ts.isIdentifier(gate) &&
          gate.text === "skipPollWhenHidden";
        if (polls && !gated) {
          const document = node.arguments[0]?.getText(source) ?? "?";
          report(
            node,
            `useQuery(${document}) polls without skipPollAttempt: skipPollWhenHidden`,
          );
        }
      } else if (isSetInterval(node)) {
        const tick = node.arguments[0];
        if (!HIDDEN_CHECK.test(tickText(tick, source, locals))) {
          report(
            node,
            "setInterval ticks without checking skipPollWhenHidden()",
          );
        }
      }
    }
    ts.forEachChild(node, visit);
  };
  visit(source);
  return offenders;
}

function readSources(): Map<string, string> {
  const sources = new Map<string, string>();
  for (const path of readdirSync(SRC_DIR, {
    recursive: true,
    encoding: "utf8",
  })) {
    if (
      /\.tsx?$/.test(path) &&
      !/\.test\.tsx?$/.test(path) &&
      !path.split(/[\\/]/).includes("__tests__") &&
      // Generated documents and types: no poller, and 2.7 MB to parse.
      !/^graphql[\\/]/.test(path)
    ) {
      sources.set(path, readFileSync(join(SRC_DIR, path), "utf8"));
    }
  }
  return sources;
}

describe("a hidden tab polls nothing (w36/m1148)", () => {
  it("skips every Apollo poll tick while hidden by default", () => {
    expect(apolloDefaultOptions.watchQuery.skipPollAttempt).toBe(
      skipPollWhenHidden,
    );
  });

  it("has no ungated poller in the dashboard", () => {
    const sources = readSources();
    expect(sources.size).toBeGreaterThan(300);
    const offenders = [...sources].flatMap(([path, text]) =>
      ungatedPollers(path, text),
    );
    expect(offenders).toEqual([]);
  });

  describe("the guard itself", () => {
    const check = (text: string) =>
      ungatedPollers("features/x/hooks/use-x.ts", text);

    it("flags a startPolling reader, destructured or not, without the gate", () => {
      expect(
        check(`
          const { data, startPolling } = useQuery(XDocument, { variables });
          useConvergingPoll(startPolling, stopPolling, converging);
        `),
      ).toEqual([
        "features/x/hooks/use-x.ts:2 useQuery(XDocument) polls without skipPollAttempt: skipPollWhenHidden",
      ]);
      expect(
        check(`
          const query = useQuery(XDocument, { variables });
          useBuildPolling(active, query.startPolling, query.stopPolling);
        `),
      ).toHaveLength(1);
      // Another hook's `query` is another binding.
      expect(
        check(`
          function useOnce() {
            const query = useQuery(XDocument, { variables });
            return query.data;
          }
          function usePolled() {
            const query = useQuery(YDocument, {
              variables,
              skipPollAttempt: skipPollWhenHidden,
            });
            useBuildPolling(active, query.startPolling, query.stopPolling);
          }
        `),
      ).toEqual([]);
    });

    it("flags a pollInterval without the gate, and not a zero one", () => {
      expect(
        check(
          `useQuery(XDocument, { pollInterval: RESOURCE_POLL_INTERVAL_MS });`,
        ),
      ).toHaveLength(1);
      expect(check(`useQuery(XDocument, { pollInterval: 0 });`)).toEqual([]);
    });

    it("accepts the gate through a spread file-local options object", () => {
      expect(
        check(`
          const listOptions = { pollInterval: 25_000, skipPollAttempt: skipPollWhenHidden };
          const { startPolling } = useQuery(XDocument, { ...listOptions, variables });
        `),
      ).toEqual([]);
    });

    it("flags a setInterval tick that does not check the tab", () => {
      expect(
        check(`
          const id = setInterval(() => setNow(Date.now()), 1_000);
          const refresh = () => setNow(Date.now());
          window.setInterval(refresh, 60_000);
        `),
      ).toEqual([
        "features/x/hooks/use-x.ts:2 setInterval ticks without checking skipPollWhenHidden()",
        "features/x/hooks/use-x.ts:4 setInterval ticks without checking skipPollWhenHidden()",
      ]);
      expect(
        check(`
          const refresh = () => {
            if (skipPollWhenHidden()) return;
            setNow(Date.now());
          };
          setInterval(refresh, 60_000);
        `),
      ).toEqual([]);
    });
  });
});
