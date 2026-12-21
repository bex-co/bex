import { readFileSync, readdirSync } from "node:fs";
import { join } from "node:path";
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
