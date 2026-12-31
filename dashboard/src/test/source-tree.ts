import { readFileSync, readdirSync } from "node:fs";
import { join, posix } from "node:path";
import ts from "typescript";

/** The dashboard's `src/`, which the source guards read. */
const SRC_DIR = join(import.meta.dirname, "..");

let read: Map<string, string> | undefined;

/**
 * Every non-test source file under `src/`, by its path from there, read once
 * per test file. The generated GraphQL documents and types are left out: they
 * hold no hook or loader, and are 2.7 MB to parse.
 */
export function readSources(): Map<string, string> {
  if (read) return read;
  const sources = new Map<string, string>();
  for (const path of readdirSync(SRC_DIR, {
    recursive: true,
    encoding: "utf8",
  })) {
    if (
      /\.tsx?$/.test(path) &&
      !/\.test\.tsx?$/.test(path) &&
      !path.split(/[\\/]/).includes("__tests__") &&
      !/^graphql[\\/]/.test(path)
    ) {
      sources.set(path, readFileSync(join(SRC_DIR, path), "utf8"));
    }
  }
  read = sources;
  return sources;
}

export function parseSource(path: string, text: string): ts.SourceFile {
  return ts.createSourceFile(
    path,
    text,
    ts.ScriptTarget.Latest,
    true,
    path.endsWith(".tsx") ? ts.ScriptKind.TSX : ts.ScriptKind.TS,
  );
}

/** The source file an import in `from` names: `@/…`, or relative to it. */
export function importedFile(
  from: string,
  specifier: string,
  sources: Map<string, string>,
): string | undefined {
  let base: string;
  if (specifier.startsWith("@/")) base = specifier.slice(2);
  else if (specifier.startsWith(".")) {
    base = posix.join(posix.dirname(from), specifier);
  } else return undefined;
  return [".ts", ".tsx", "/index.ts", "/index.tsx"]
    .map((end) => base + end)
    .find((path) => sources.has(path));
}

export type Locals = Map<string, ts.Expression>;

/** Every `const name = <initializer>` in the file, at any depth. */
export function localConstants(source: ts.SourceFile): Locals {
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

export function unwrap(node: ts.Expression): ts.Expression {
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
export function optionProperties(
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
  // `useKeptAnswer(useQuery(…))` hands the query's own `startPolling` on.
  const declaration = isKeptAnswer(call.parent)
    ? call.parent.parent
    : call.parent;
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

/** Whether `node` is the call `useKeptAnswer(…)`. */
export function isKeptAnswer(node: ts.Node): node is ts.CallExpression {
  return (
    ts.isCallExpression(node) &&
    ts.isIdentifier(node.expression) &&
    node.expression.text === "useKeptAnswer"
  );
}

/** Whether a `useQuery` call with these options polls: a non-zero
 *  `pollInterval`, or a result whose `startPolling` its scope uses. */
export function queryPolls(
  call: ts.CallExpression,
  options: Map<string, ts.Expression>,
  source: ts.SourceFile,
): boolean {
  const interval = options.get("pollInterval");
  const byInterval =
    interval !== undefined &&
    !(ts.isNumericLiteral(interval) && Number(interval.text) === 0);
  return byInterval || startsPolling(call, source);
}
