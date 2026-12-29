import fs from "fs";
import path from "path";
import ts from "typescript";

/**
 * A screen nobody can see asks for nothing (w5/m1154). Covered screens stay
 * mounted, so a poll that skips the shared hook goes on under the one in view.
 * Every `pollInterval` comes from `useForegroundPollInterval`; anything else
 * that repeats or recovers on its own is listed here with its reason.
 */
const INTERVALS: Record<string, string> = {
  "src/features/capabilities/capabilities-provider.tsx":
    "access expires after 30 s for the whole app",
  "src/features/notifications/notifications-provider.tsx":
    "the unread badge shows on every tab",
};
const APP_RECOVERIES: Record<string, string> = {
  "src/features/auth/auth-provider.tsx":
    "a closed session is opened again for the whole app",
  "src/features/capabilities/capabilities-provider.tsx":
    "access is confirmed for the whole app",
  "src/features/logs/use-log-session.ts":
    "a stream, or reads in its place, which nothing in the app covers",
};
const HOOKS = "src/common/hooks/use-recovery.ts";

/** Whether every value `node` can take is 0 or comes from the shared hook. */
function followsFocus(node: ts.Expression, source: ts.SourceFile): boolean {
  if (ts.isNumericLiteral(node)) return node.text === "0";
  if (ts.isParenthesizedExpression(node))
    return followsFocus(node.expression, source);
  if (ts.isConditionalExpression(node))
    return (
      followsFocus(node.whenTrue, source) &&
      followsFocus(node.whenFalse, source)
    );
  if (ts.isCallExpression(node))
    return node.expression.getText(source) === "useForegroundPollInterval";
  if (!ts.isIdentifier(node)) return false;
  const values: boolean[] = [];
  walk(source, (declaration) => {
    if (
      ts.isVariableDeclaration(declaration) &&
      declaration.name.getText(source) === node.text
    )
      values.push(
        declaration.initializer !== undefined &&
          followsFocus(declaration.initializer, source),
      );
    // Handed in by a caller, whose own `pollInterval` is checked.
    if (
      ts.isBindingElement(declaration) &&
      ts.isParameter(declaration.parent.parent) &&
      declaration.name.getText(source) === node.text
    )
      values.push(node.text === "pollInterval" && !declaration.initializer);
  });
  return values.length > 0 && values.every(Boolean);
}

function walk(node: ts.Node, visit: (node: ts.Node) => void) {
  visit(node);
  ts.forEachChild(node, (child) => walk(child, visit));
}

function problems(file: string, text: string): string[] {
  const source = ts.createSourceFile(
    file,
    text,
    ts.ScriptTarget.Latest,
    true,
    file.endsWith("x") ? ts.ScriptKind.TSX : ts.ScriptKind.TS,
  );
  const found: string[] = [];
  walk(source, (node) => {
    if (
      ts.isPropertyAssignment(node) &&
      node.name.getText(source).replace(/["']/g, "") === "pollInterval" &&
      !followsFocus(node.initializer, source)
    )
      found.push(`${file}: pollInterval`);
    if (
      ts.isShorthandPropertyAssignment(node) &&
      node.name.text === "pollInterval" &&
      !followsFocus(node.name, source)
    )
      found.push(`${file}: pollInterval`);
    if (ts.isIdentifier(node) && node.text === "startPolling")
      found.push(`${file}: startPolling`);
    if (!ts.isCallExpression(node)) return;
    const called = node.expression.getText(source).split(".").at(-1);
    if (called === "setInterval" && !Object.hasOwn(INTERVALS, file))
      found.push(`${file}: setInterval`);
    if (
      called === "useRecovery" &&
      file !== HOOKS &&
      !Object.hasOwn(APP_RECOVERIES, file)
    )
      found.push(`${file}: useRecovery`);
  });
  return found;
}

function appSources(): string[] {
  return ["src", "app"].flatMap((root) =>
    fs
      .readdirSync(path.resolve(process.cwd(), root), { recursive: true })
      .map((entry) => `${root}/${String(entry)}`)
      .filter((file) => /\.tsx?$/.test(file) && !file.includes("__tests__")),
  );
}

describe("covered screens ask for nothing", () => {
  it("takes every poll from the shared focus rule", () => {
    expect(
      appSources().flatMap((file) =>
        problems(file, fs.readFileSync(path.resolve(file), "utf8")),
      ),
    ).toEqual([]);
  });

  it("refuses the ways around it", () => {
    const screen = (code: string) => problems("src/screen.tsx", code);
    for (const [code, problem] of [
      ["useQuery(Q, { pollInterval: 30_000 })", "pollInterval"],
      ['useQuery(Q, { "pollInterval": 30_000 })', "pollInterval"],
      ["useQuery(Q, { pollInterval: online ? 30_000 : 0 })", "pollInterval"],
      [
        "const pollInterval = 5_000; useQuery(Q, { pollInterval })",
        "pollInterval",
      ],
      ["useQuery(Q, { pollInterval: EVERY })", "pollInterval"],
      ["const { startPolling } = useQuery(Q)", "startPolling"],
      ["query.startPolling(5_000)", "startPolling"],
      ["setInterval(refetch, 5_000)", "setInterval"],
      ["globalThis.setInterval(refetch, 5_000)", "setInterval"],
      ["useRecovery({ attempt })", "useRecovery"],
    ] as const)
      expect(screen(code)).toEqual([`src/screen.tsx: ${problem}`]);
    for (const code of [
      "useQuery(Q, { pollInterval: useForegroundPollInterval() })",
      "const every = useForegroundPollInterval(60_000); useQuery(Q, { pollInterval: active ? every : 0 })",
      "function useFeed({ pollInterval }) { useQuery(Q, { pollInterval }) }",
      "useScreenRecovery({ query, attempt })",
    ])
      expect(screen(code)).toEqual([]);
  });
});
